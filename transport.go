package yunexpress

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

type callOptions struct {
	hasAcceptLanguage bool
	acceptLanguage    string
}

// CallOption customizes a single API call.
type CallOption func(*callOptions)

// WithAcceptLanguage overrides the Accept-Language header for a single call.
// Passing an empty string suppresses the header for that call.
func WithAcceptLanguage(lang string) CallOption {
	return func(o *callOptions) {
		o.hasAcceptLanguage = true
		o.acceptLanguage = strings.TrimSpace(lang)
	}
}

func applyCallOptions(opts []CallOption) callOptions {
	var out callOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&out)
		}
	}
	return out
}

type requestSpec struct {
	op           string
	method       string
	path         string
	query        url.Values
	body         []byte
	contentType  string
	fileGateway  bool
	signBody     bool
	extraHeaders http.Header
}

func (s requestSpec) requestTarget() string {
	if len(s.query) == 0 {
		return s.path
	}
	return s.path + "?" + s.query.Encode()
}

type httpResult struct {
	status int
	header http.Header
	body   []byte
}

type errorEnvelopeFields struct {
	Success   *bool      `json:"success"`
	Code      FlexString `json:"code"`
	Msg       string     `json:"msg"`
	Message   string     `json:"message"`
	Masg      string     `json:"masg"`
	RequestID string     `json:"request_id"`
	Detail    any        `json:"detail"`
}

func parseErrorEnvelope(body []byte) (errorEnvelopeFields, error) {
	var f errorEnvelopeFields
	err := json.Unmarshal(body, &f)
	return f, err
}

func (f errorEnvelopeFields) resolvedMessage() string {
	for _, s := range []string{f.Msg, f.Message, f.Masg} {
		if v := strings.TrimSpace(s); v != "" {
			return truncateText(v, 1024)
		}
	}
	if f.Detail != nil {
		if s, ok := f.Detail.(string); ok {
			if v := strings.TrimSpace(s); v != "" {
				return truncateText(v, 1024)
			}
		} else if b, err := json.Marshal(f.Detail); err == nil {
			if v := strings.TrimSpace(string(b)); v != "" && v != "null" {
				return truncateText(v, 1024)
			}
		}
	}
	return ""
}

func apiErrorFromFields(op string, status int, f errorEnvelopeFields, body []byte) *APIError {
	msg := f.resolvedMessage()
	if msg == "" {
		msg = http.StatusText(status)
	}
	msg = redactSensitive(msg)
	return &APIError{
		Op:         op,
		HTTPStatus: status,
		Code:       string(f.Code),
		Message:    msg,
		RequestID:  f.RequestID,
		RawBody:    sanitizeErrorBody(string(body)),
	}
}

func apiErrorFromResponse(op string, status int, body []byte) *APIError {
	if json.Valid(body) {
		if f, err := parseErrorEnvelope(body); err == nil {
			ae := apiErrorFromFields(op, status, f, body)
			// A JSON response with no envelope fields at all still deserves a
			// readable message; use the raw body when it is not just "{}".
			if ae.Code == "" && ae.RequestID == "" && strings.TrimSpace(string(body)) != "{}" {
				if trimmed := strings.TrimSpace(string(body)); trimmed != "" && trimmed != "null" && f.resolvedMessage() == "" {
					ae.Message = redactSensitive(truncateText(trimmed, 1024))
				}
			}
			return ae
		}
	}
	msg := strings.TrimSpace(string(body))
	if msg == "" {
		msg = http.StatusText(status)
	}
	return &APIError{
		Op:         op,
		HTTPStatus: status,
		Code:       "",
		Message:    redactSensitive(truncateText(msg, 1024)),
		RawBody:    sanitizeErrorBody(string(body)),
	}
}

func isSuccessCode(code string) bool {
	switch strings.TrimSpace(code) {
	case "", "0", "200", "00000000":
		return true
	default:
		return false
	}
}

// decodeAPIResponse validates the common response envelope and decodes the
// response body into out.
func decodeAPIResponse(op string, body []byte, out any) error {
	if len(bytes.TrimSpace(body)) == 0 {
		return &DecodeError{Op: op, HTTPStatus: http.StatusOK, Err: errors.New("empty response body")}
	}
	f, err := parseErrorEnvelope(body)
	if err != nil {
		return &DecodeError{
			Op:         op,
			HTTPStatus: http.StatusOK,
			Err:        fmt.Errorf("invalid JSON: %w", err),
			Body:       truncateText(string(body), 512),
		}
	}
	if f.Success != nil {
		if !*f.Success {
			return apiErrorFromFields(op, http.StatusOK, f, body)
		}
	} else if code := strings.TrimSpace(string(f.Code)); !isSuccessCode(code) {
		return apiErrorFromFields(op, http.StatusOK, f, body)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return &DecodeError{
			Op:         op,
			HTTPStatus: http.StatusOK,
			Err:        err,
			Body:       truncateText(string(body), 512),
		}
	}
	return nil
}

func (c *Client) send(ctx context.Context, spec requestSpec, opts []CallOption) (*httpResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.cfg.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.cfg.Timeout)
		defer cancel()
	}
	co := applyCallOptions(opts)
	target := spec.requestTarget()
	base := c.baseURL
	if spec.fileGateway {
		base = c.fileBaseURL
	}
	fullURL := base + target

	var last *httpResult
	for attempt := 0; attempt < 2; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		token, err := c.ensureToken(ctx)
		if err != nil {
			return nil, err
		}
		dateMs := c.now().UnixMilli()
		bodyForSign := spec.body
		if !spec.signBody {
			bodyForSign = nil
		}
		sign := Sign(c.cfg.AppSecret, dateMs, spec.method, target, bodyForSign)

		var reader io.Reader
		if len(spec.body) > 0 {
			reader = bytes.NewReader(spec.body)
		}
		req, err := http.NewRequestWithContext(ctx, spec.method, fullURL, reader)
		if err != nil {
			return nil, err
		}
		for k, values := range spec.extraHeaders {
			for _, v := range values {
				req.Header.Add(k, v)
			}
		}
		req.Header.Set("token", token)
		req.Header.Set("date", strconv.FormatInt(dateMs, 10))
		req.Header.Set("sign", sign)
		if spec.contentType != "" {
			req.Header.Set("Content-Type", spec.contentType)
		}
		if co.hasAcceptLanguage {
			if co.acceptLanguage != "" {
				req.Header.Set("Accept-Language", co.acceptLanguage)
			} else {
				req.Header.Del("Accept-Language")
			}
		} else if c.cfg.AcceptLanguage != "" && req.Header.Get("Accept-Language") == "" {
			req.Header.Set("Accept-Language", c.cfg.AcceptLanguage)
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, c.maxResponseBytes+1))
		closeErr := resp.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
		if int64(len(raw)) > c.maxResponseBytes {
			return nil, &ResponseTooLargeError{Op: spec.op, Limit: c.maxResponseBytes}
		}
		last = &httpResult{status: resp.StatusCode, header: resp.Header.Clone(), body: raw}
		if attempt == 0 && c.isTokenInvalidResult(last) {
			c.invalidateToken(token)
			continue
		}
		return last, nil
	}
	return last, nil
}

func (c *Client) isTokenInvalidResult(res *httpResult) bool {
	if res == nil {
		return false
	}
	f, err := parseErrorEnvelope(res.body)
	if err != nil {
		return false
	}
	if f.Code != FlexString(tokenInvalidCode) {
		return false
	}
	if f.Success != nil && *f.Success {
		return false
	}
	return res.status == http.StatusUnauthorized || (res.status >= 200 && res.status < 300)
}

func (c *Client) execute(ctx context.Context, op string, spec requestSpec, opts []CallOption) ([]byte, error) {
	res, err := c.send(ctx, spec, opts)
	if err != nil {
		return nil, err
	}
	if res.status < 200 || res.status >= 300 {
		return nil, apiErrorFromResponse(op, res.status, res.body)
	}
	return res.body, nil
}

func (c *Client) doQuery(ctx context.Context, op, method, path string, query url.Values, opts []CallOption) ([]byte, error) {
	spec := requestSpec{
		op:       op,
		method:   method,
		path:     path,
		query:    query,
		signBody: true,
	}
	return c.execute(ctx, op, spec, opts)
}

func (c *Client) doJSON(ctx context.Context, op, path string, payload any, opts []CallOption) ([]byte, error) {
	var body []byte
	if payload == nil {
		body = []byte("{}")
	} else {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("yunexpress: encode %s request: %w", op, err)
		}
		body = b
	}
	spec := requestSpec{
		op:          op,
		method:      http.MethodPost,
		path:        path,
		body:        body,
		contentType: "application/json;charset=utf-8",
		signBody:    true,
	}
	return c.execute(ctx, op, spec, opts)
}

// RawRequest is an escape hatch for calling endpoints that are not covered by
// the generated typed methods. Path must start with "/" and must not contain a
// query string; use Query for query parameters.
type RawRequest struct {
	Method      string
	Path        string
	Query       url.Values
	JSONBody    any
	Body        []byte
	Headers     http.Header
	FileGateway bool
}

// RawResponse is returned by Do. Non-2xx HTTP responses are returned as a
// RawResponse without an error so callers can inspect the raw exchange.
type RawResponse struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

func validRawPath(path string) bool {
	if !strings.HasPrefix(path, "/") {
		return false
	}
	for i := 0; i < len(path); i++ {
		c := path[i]
		if c <= 0x20 || c == 0x7f || c == '?' || c == '#' {
			return false
		}
	}
	return true
}

// Do sends a signed raw request. It handles token acquisition and retries once
// when the gateway reports an invalid/expired token.
func (c *Client) Do(ctx context.Context, req RawRequest) (*RawResponse, error) {
	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method == "" {
		return nil, errors.New("yunexpress: raw request method is required")
	}
	if !validRawPath(req.Path) {
		return nil, errors.New("yunexpress: raw request path must start with '/' and must not contain '?', '#', whitespace, or control characters")
	}
	var body []byte
	contentType := ""
	if req.Headers != nil {
		contentType = req.Headers.Get("Content-Type")
	}
	switch {
	case req.Body != nil:
		body = req.Body
	case req.JSONBody != nil:
		b, err := json.Marshal(req.JSONBody)
		if err != nil {
			return nil, fmt.Errorf("yunexpress: encode raw request: %w", err)
		}
		body = b
		if contentType == "" {
			contentType = "application/json;charset=utf-8"
		}
	}
	query := req.Query
	if len(query) > 0 {
		// Copy to avoid surprising callers if Encode is called concurrently.
		copied := make(url.Values, len(query))
		keys := make([]string, 0, len(query))
		for k := range query {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			copied[k] = append([]string(nil), query[k]...)
		}
		query = copied
	}
	spec := requestSpec{
		op:           "Raw." + method + " " + req.Path,
		method:       method,
		path:         req.Path,
		query:        query,
		body:         body,
		contentType:  contentType,
		fileGateway:  req.FileGateway,
		signBody:     true,
		extraHeaders: req.Headers,
	}
	res, err := c.send(ctx, spec, nil)
	if err != nil {
		return nil, err
	}
	return &RawResponse{StatusCode: res.status, Header: res.header, Body: res.body}, nil
}

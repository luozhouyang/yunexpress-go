package yunexpress

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type capturedRequest struct {
	Method     string
	Path       string
	RawQuery   string
	RequestURI string
	Header     http.Header
	Body       []byte
}

func newSignedTestClient(t *testing.T, apiHandler func(w http.ResponseWriter, r *http.Request, body []byte)) (*Client, *[]capturedRequest, *int32) {
	t.Helper()
	var apiCalls int32
	var mu = make(chan struct{}, 1)
	mu <- struct{}{}
	captured := []capturedRequest{}
	var tokenCalls int32
	var currentToken atomic.Value
	currentToken.Store("tok-1")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == tokenPath {
			n := atomic.AddInt32(&tokenCalls, 1)
			tok := "tok-1"
			if n > 1 {
				tok = "tok-" + jsonInt(int64(n))
			}
			currentToken.Store(tok)
			_, _ = w.Write([]byte(tokenJSON(tok, 7200)))
			return
		}
		atomic.AddInt32(&apiCalls, 1)
		body, _ := io.ReadAll(r.Body)
		<-mu
		captured = append(captured, capturedRequest{
			Method: r.Method, Path: r.URL.Path, RawQuery: r.URL.RawQuery,
			RequestURI: r.RequestURI, Header: r.Header.Clone(), Body: body,
		})
		mu <- struct{}{}
		apiHandler(w, r, body)
	}))
	t.Cleanup(srv.Close)
	cfg := validConfig()
	cfg.BaseURL = srv.URL
	cfg.FileBaseURL = srv.URL
	cfg.Timeout = 5 * time.Second
	c, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	c.now = func() time.Time { return time.UnixMilli(1700000000000) }
	t.Cleanup(func() {})
	return c, &captured, &apiCalls
}

func assertSignedHeaders(t *testing.T, got capturedRequest, token, method, target string, body []byte) {
	t.Helper()
	wantDate := "1700000000000"
	if got.Header.Get("token") != token {
		t.Errorf("token header = %q, want %q", got.Header.Get("token"), token)
	}
	if got.Header.Get("date") != wantDate {
		t.Errorf("date header = %q, want %q", got.Header.Get("date"), wantDate)
	}
	wantSign := Sign("super-secret-value", 1700000000000, method, target, body)
	if got.Header.Get("sign") != wantSign {
		t.Errorf("sign header = %q, want %q (content=%q)", got.Header.Get("sign"), wantSign, SignContent(1700000000000, method, target, body))
	}
}

func TestDoJSON_SignsExactBodyAndHeaders(t *testing.T) {
	c, captured, _ := newSignedTestClient(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
		_, _ = w.Write([]byte(`{"t":"1700000000000","success":true,"code":"00000000","msg":"ok","result":{"ok":true}}`))
	})
	type reqBody struct {
		B string `json:"b"`
		A int    `json:"a"`
	}
	c.cfg.AcceptLanguage = "zh-CN"
	out, err := c.doJSON(context.Background(), "Test.Op", "/v1/test", &reqBody{B: "x", A: 1}, []CallOption{WithAcceptLanguage("en-US")})
	if err != nil {
		t.Fatalf("doJSON: %v", err)
	}
	var decoded struct {
		Envelope
		Result struct {
			OK bool `json:"ok"`
		} `json:"result"`
	}
	if err := decodeAPIResponse("Test.Op", out, &decoded); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !decoded.Result.OK {
		t.Fatalf("result = %+v", decoded.Result)
	}
	if len(*captured) != 1 {
		t.Fatalf("captured %d requests", len(*captured))
	}
	got := (*captured)[0]
	if got.Method != http.MethodPost || got.Path != "/v1/test" {
		t.Fatalf("request = %s %s", got.Method, got.Path)
	}
	if string(got.Body) != `{"b":"x","a":1}` {
		t.Fatalf("body = %s", got.Body)
	}
	if ct := got.Header.Get("Content-Type"); ct != "application/json;charset=utf-8" {
		t.Fatalf("Content-Type = %q", ct)
	}
	if lang := got.Header.Get("Accept-Language"); lang != "en-US" {
		t.Fatalf("Accept-Language = %q", lang)
	}
	assertSignedHeaders(t, got, "tok-1", http.MethodPost, "/v1/test", got.Body)
}

func TestDoJSON_DefaultAcceptLanguageAndNilRequest(t *testing.T) {
	c, captured, _ := newSignedTestClient(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
		_, _ = w.Write([]byte(`{"success":true}`))
	})
	c.cfg.AcceptLanguage = "zh-CN"
	if _, err := c.doJSON(context.Background(), "Test.Op", "/v1/test", nil, nil); err != nil {
		t.Fatalf("doJSON: %v", err)
	}
	got := (*captured)[0]
	if got.Header.Get("Accept-Language") != "zh-CN" {
		t.Fatalf("Accept-Language = %q", got.Header.Get("Accept-Language"))
	}
	if string(got.Body) != `{}` {
		t.Fatalf("nil request body = %q, want {}", got.Body)
	}
}

func TestDoJSON_MarshalErrorDoesNotSend(t *testing.T) {
	c, _, apiCalls := newSignedTestClient(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
		t.Fatal("api must not be called")
	})
	_, err := c.doJSON(context.Background(), "Test.Op", "/v1/test", make(chan int), nil)
	if err == nil {
		t.Fatal("expected marshal error")
	}
	if atomic.LoadInt32(apiCalls) != 0 {
		t.Fatalf("api calls = %d", *apiCalls)
	}
}

func TestDoQuery_EncodesAndSignsTarget(t *testing.T) {
	c, captured, _ := newSignedTestClient(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
		_, _ = w.Write([]byte(`{"success":true,"code":"00000000","result":[]}`))
	})
	q := url.Values{}
	q.Set("b", "2")
	q.Set("a", "1 2")
	q.Set("country_code", "US")
	if _, err := c.doQuery(context.Background(), "Basic.ListProducts", http.MethodGet, "/v1/basic-data/products/getlist", q, nil); err != nil {
		t.Fatalf("doQuery: %v", err)
	}
	got := (*captured)[0]
	wantQuery := "a=1+2&b=2&country_code=US"
	if got.RawQuery != wantQuery {
		t.Fatalf("raw query = %q, want %q", got.RawQuery, wantQuery)
	}
	if got.Method != http.MethodGet || got.Path != "/v1/basic-data/products/getlist" {
		t.Fatalf("request = %s %s", got.Method, got.Path)
	}
	if len(got.Body) != 0 {
		t.Fatalf("GET body = %q, want empty", got.Body)
	}
	if ct := got.Header.Get("Content-Type"); ct != "" {
		t.Fatalf("GET Content-Type = %q, want empty", ct)
	}
	target := "/v1/basic-data/products/getlist?" + wantQuery
	assertSignedHeaders(t, got, "tok-1", http.MethodGet, target, nil)
}

func TestDoQuery_NoParamsSignsPathOnly(t *testing.T) {
	c, captured, _ := newSignedTestClient(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
		_, _ = w.Write([]byte(`{"success":true,"result":{}}`))
	})
	if _, err := c.doQuery(context.Background(), "Basic.ListCountries", http.MethodGet, "/v1/basic-data/countries/getlist", nil, nil); err != nil {
		t.Fatalf("doQuery: %v", err)
	}
	got := (*captured)[0]
	if got.RawQuery != "" {
		t.Fatalf("raw query = %q", got.RawQuery)
	}
	assertSignedHeaders(t, got, "tok-1", http.MethodGet, "/v1/basic-data/countries/getlist", nil)
}

func TestDecodeAPIResponse(t *testing.T) {
	type result struct {
		Value string `json:"value"`
	}
	type resp struct {
		Envelope
		Result *result `json:"result"`
	}
	tests := []struct {
		name     string
		body     string
		wantErr  string // "", "api", "decode"
		wantCode string
	}{
		{name: "success true with unusual code", body: `{"success":true,"code":"4100001","result":{"value":"v"}}`, wantErr: ""},
		{name: "success false", body: `{"success":false,"code":"02030001","msg":"bad order","request_id":"req-9","result":null}`, wantErr: "api", wantCode: "02030001"},
		{name: "success absent success code 00000000", body: `{"code":"00000000","result":{"value":"v"}}`, wantErr: ""},
		{name: "success absent success code 0", body: `{"code":"0","result":{}}`, wantErr: ""},
		{name: "success absent success code 200", body: `{"code":"200","result":{}}`, wantErr: ""},
		{name: "success absent empty code", body: `{"result":{}}`, wantErr: ""},
		{name: "success absent error code", body: `{"code":"02030001","msg":"bad"}`, wantErr: "api", wantCode: "02030001"},
		{name: "success absent numeric error code", body: `{"code":2030001,"msg":"bad"}`, wantErr: "api", wantCode: "2030001"},
		{name: "invalid json", body: `not-json`, wantErr: "decode"},
		{name: "empty body", body: ``, wantErr: "decode"},
		{name: "result wrong type", body: `{"success":true,"result":"oops"}`, wantErr: "decode"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out resp
			err := decodeAPIResponse("Test.Op", []byte(tt.body), &out)
			switch tt.wantErr {
			case "":
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			case "api":
				var apiErr *APIError
				if !errors.As(err, &apiErr) {
					t.Fatalf("err = %T %v, want *APIError", err, err)
				}
				if apiErr.HTTPStatus != http.StatusOK {
					t.Fatalf("status = %d", apiErr.HTTPStatus)
				}
				if apiErr.Code != tt.wantCode {
					t.Fatalf("code = %q, want %q", apiErr.Code, tt.wantCode)
				}
				if apiErr.RawBody == "" {
					t.Fatal("RawBody empty")
				}
			case "decode":
				var decErr *DecodeError
				if !errors.As(err, &decErr) {
					t.Fatalf("err = %T %v, want *DecodeError", err, err)
				}
			}
		})
	}
}

func TestDo_HTTPErrorMapping(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		body       string
		wantCode   string
		wantMsgSub string
		wantReqID  string
	}{
		{name: "json gateway error", status: 403, body: `{"code":"0200403101","message":"no permission","request_id":"r-1"}`, wantCode: "0200403101", wantMsgSub: "no permission", wantReqID: "r-1"},
		{name: "json msg field", status: 400, body: `{"success":false,"code":"0200400000","msg":"bad request"}`, wantCode: "0200400000", wantMsgSub: "bad request"},
		{name: "non json error", status: 502, body: `upstream unavailable`, wantMsgSub: "upstream unavailable"},
		{name: "rate limit", status: 429, body: `{"code":"0200429001","msg":"too many requests","request_id":"r-2"}`, wantCode: "0200429001", wantMsgSub: "too many requests", wantReqID: "r-2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, _, _ := newSignedTestClient(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			})
			_, err := c.doJSON(context.Background(), "Test.Op", "/v1/test", struct{}{}, nil)
			if err == nil {
				t.Fatal("expected error")
			}
			var apiErr *APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("err = %T %v", err, err)
			}
			if apiErr.HTTPStatus != tt.status {
				t.Fatalf("status = %d, want %d", apiErr.HTTPStatus, tt.status)
			}
			if apiErr.Code != tt.wantCode {
				t.Fatalf("code = %q, want %q", apiErr.Code, tt.wantCode)
			}
			if !strings.Contains(apiErr.Message, tt.wantMsgSub) {
				t.Fatalf("message = %q, want %q", apiErr.Message, tt.wantMsgSub)
			}
			if apiErr.RequestID != tt.wantReqID {
				t.Fatalf("request_id = %q, want %q", apiErr.RequestID, tt.wantReqID)
			}
			if strings.Contains(apiErr.Error(), "super-secret") || strings.Contains(apiErr.Error(), "tok-1") {
				t.Fatalf("sensitive data leaked in %q", apiErr.Error())
			}
		})
	}
}

func TestDo_TokenInvalidRetriesOnceOn401(t *testing.T) {
	var tokenCalls, apiCalls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == tokenPath {
			n := atomic.AddInt32(&tokenCalls, 1)
			_, _ = w.Write([]byte(tokenJSON("tok-"+jsonInt(int64(n)), 7200)))
			return
		}
		atomic.AddInt32(&apiCalls, 1)
		if r.Header.Get("token") == "tok-1" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"success":false,"code":"0200401002","msg":"访问令牌无效或已过期"}`))
			return
		}
		body, _ := io.ReadAll(r.Body)
		wantSign := Sign("super-secret-value", 1700000000000, http.MethodPost, "/v1/test", body)
		if r.Header.Get("sign") != wantSign {
			t.Errorf("resign mismatch after token refresh")
		}
		_, _ = w.Write([]byte(`{"success":true,"result":{"ok":true}}`))
	}))
	defer srv.Close()
	cfg := validConfig()
	cfg.BaseURL = srv.URL
	cfg.FileBaseURL = srv.URL
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	c.now = func() time.Time { return time.UnixMilli(1700000000000) }
	out, err := c.doJSON(context.Background(), "Test.Op", "/v1/test", struct{}{}, nil)
	if err != nil {
		t.Fatalf("doJSON: %v", err)
	}
	if !bytes.Contains(out, []byte(`"success":true`)) {
		t.Fatalf("out = %s", out)
	}
	if got := atomic.LoadInt32(&tokenCalls); got != 2 {
		t.Fatalf("token calls = %d, want 2", got)
	}
	if got := atomic.LoadInt32(&apiCalls); got != 2 {
		t.Fatalf("api calls = %d, want 2", got)
	}
}

func TestDo_TokenInvalidRetriesOnceOn200Envelope(t *testing.T) {
	var tokenCalls, apiCalls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == tokenPath {
			n := atomic.AddInt32(&tokenCalls, 1)
			_, _ = w.Write([]byte(tokenJSON("tok-"+jsonInt(int64(n)), 7200)))
			return
		}
		atomic.AddInt32(&apiCalls, 1)
		if r.Header.Get("token") == "tok-1" {
			_, _ = w.Write([]byte(`{"success":false,"code":"0200401002","msg":"token invalid"}`))
			return
		}
		_, _ = w.Write([]byte(`{"success":true,"result":{"ok":true}}`))
	}))
	defer srv.Close()
	cfg := validConfig()
	cfg.BaseURL = srv.URL
	cfg.FileBaseURL = srv.URL
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	c.now = func() time.Time { return time.UnixMilli(1700000000000) }
	if _, err := c.doJSON(context.Background(), "Test.Op", "/v1/test", struct{}{}, nil); err != nil {
		t.Fatalf("doJSON: %v", err)
	}
	if tokenCalls != 2 || apiCalls != 2 {
		t.Fatalf("calls token=%d api=%d, want 2/2", tokenCalls, apiCalls)
	}
}

func TestDo_TokenInvalidStopsAfterOneRetry(t *testing.T) {
	var tokenCalls, apiCalls int32
	c, _, _ := newSignedTestClient(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
		atomic.AddInt32(&apiCalls, 1)
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"success":false,"code":"0200401002","msg":"still invalid"}`))
	})
	_ = tokenCalls
	_, err := c.doJSON(context.Background(), "Test.Op", "/v1/test", struct{}{}, nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || !apiErr.TokenInvalid() {
		t.Fatalf("err = %T %v, want token-invalid APIError", err, err)
	}
	if got := atomic.LoadInt32(&apiCalls); got != 2 {
		t.Fatalf("api calls = %d, want 2", got)
	}
}

func TestDo_NonTokenErrorsAreNotRetried(t *testing.T) {
	for _, status := range []int{400, 401, 403, 429, 500, 503} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var apiCalls int32
			c, _, _ := newSignedTestClient(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
				atomic.AddInt32(&apiCalls, 1)
				w.WriteHeader(status)
				if status == 401 {
					_, _ = w.Write([]byte(`{"code":"0200401001","msg":"missing token"}`))
				} else {
					_, _ = w.Write([]byte(`{"code":"0200400000","msg":"fail"}`))
				}
			})
			if _, err := c.doJSON(context.Background(), "Test.Op", "/v1/test", struct{}{}, nil); err == nil {
				t.Fatal("expected error")
			}
			if got := atomic.LoadInt32(&apiCalls); got != 1 {
				t.Fatalf("api calls = %d, want 1", got)
			}
		})
	}
}

func TestDo_ContextCanceledBeforeSend(t *testing.T) {
	c, _, apiCalls := newSignedTestClient(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
		t.Error("api must not be called")
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := c.doJSON(ctx, "Test.Op", "/v1/test", struct{}{}, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if got := atomic.LoadInt32(apiCalls); got != 0 {
		t.Fatalf("api calls = %d", got)
	}
}

func TestDo_ResponseTooLarge(t *testing.T) {
	c, _, _ := newSignedTestClient(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
		_, _ = w.Write([]byte(`{"success":true,"padding":"01234567890123456789"}`))
	})
	c.maxResponseBytes = 16
	_, err := c.doJSON(context.Background(), "Test.Op", "/v1/test", struct{}{}, nil)
	var tooLarge *ResponseTooLargeError
	if !errors.As(err, &tooLarge) {
		t.Fatalf("err = %T %v, want *ResponseTooLargeError", err, err)
	}
	if tooLarge.Limit != 16 {
		t.Fatalf("limit = %d", tooLarge.Limit)
	}
}

func TestDo_RawRequestAndNon2xx(t *testing.T) {
	c, captured, _ := newSignedTestClient(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
		w.Header().Set("X-Test", "yes")
		w.WriteHeader(http.StatusTeapot)
		_, _ = w.Write([]byte(`raw-body`))
	})
	raw, err := c.Do(context.Background(), RawRequest{
		Method:   http.MethodPost,
		Path:     "/v1/raw",
		Query:    url.Values{"q": {"x"}},
		JSONBody: map[string]any{"z": 1},
		Headers:  http.Header{"X-Custom": {"v"}},
	})
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	if raw.StatusCode != http.StatusTeapot || string(raw.Body) != "raw-body" || raw.Header.Get("X-Test") != "yes" {
		t.Fatalf("raw response = %+v body=%q", raw, raw.Body)
	}
	got := (*captured)[0]
	if got.Header.Get("X-Custom") != "v" {
		t.Fatalf("custom header missing: %v", got.Header)
	}
	if string(got.Body) != `{"z":1}` {
		t.Fatalf("body = %s", got.Body)
	}
	assertSignedHeaders(t, got, "tok-1", http.MethodPost, "/v1/raw?q=x", got.Body)
}

func TestDo_RawValidation(t *testing.T) {
	c := newCoreTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == tokenPath {
			_, _ = w.Write([]byte(tokenJSON("tok-1", 7200)))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	})
	if _, err := c.Do(context.Background(), RawRequest{Method: "", Path: "/x"}); err == nil {
		t.Fatal("expected error for empty method")
	}
	if _, err := c.Do(context.Background(), RawRequest{Method: http.MethodGet, Path: ""}); err == nil {
		t.Fatal("expected error for empty path")
	}
	if _, err := c.Do(context.Background(), RawRequest{Method: http.MethodGet, Path: "no-slash"}); err == nil {
		t.Fatal("expected error for relative path")
	}
	for _, badPath := range []string{"/v1/x y", "/v1/x#frag", "/v1/x?q=1", "/v1/x\n"} {
		if _, err := c.Do(context.Background(), RawRequest{Method: http.MethodGet, Path: badPath}); err == nil {
			t.Fatalf("expected error for invalid path %q", badPath)
		}
	}
}

func TestDefaultHTTPClientDoesNotFollowRedirects(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == tokenPath {
			_, _ = w.Write([]byte(tokenJSON("tok-1", 7200)))
			return
		}
		atomic.AddInt32(&hits, 1)
		if r.URL.Path == "/v1/redirect" {
			http.Redirect(w, r, "/v1/target", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer srv.Close()
	cfg := validConfig()
	cfg.BaseURL = srv.URL
	cfg.FileBaseURL = srv.URL
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := c.Do(context.Background(), RawRequest{Method: http.MethodGet, Path: "/v1/redirect"})
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	if raw.StatusCode != http.StatusFound {
		t.Fatalf("status = %d, want 302", raw.StatusCode)
	}
	if atomic.LoadInt32(&hits) != 1 {
		t.Fatalf("redirect was followed")
	}
}

func TestTokenRequestFailurePropagatesAuthError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"code":"0200412002","message":"bad credentials"}`))
	}))
	defer srv.Close()
	cfg := validConfig()
	cfg.BaseURL = srv.URL
	cfg.FileBaseURL = srv.URL
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Do(context.Background(), RawRequest{Method: http.MethodGet, Path: "/v1/x"})
	var authErr *AuthError
	if !errors.As(err, &authErr) {
		t.Fatalf("err = %T %v, want *AuthError", err, err)
	}
}

// Ensure json.Number doesn't accidentally appear in generated query code expectations.
var _ = json.Number("")

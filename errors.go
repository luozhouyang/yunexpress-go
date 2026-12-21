package yunexpress

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"
)

const maxErrorBodyBytes = 4096

// sensitiveKVPattern redacts values that look like credentials in raw error
// bodies or messages before they are stored on error values.
var sensitiveKVPattern = regexp.MustCompile(`(?i)("?(?:appsecret|sourcekey|accesstoken|token|sign)"?\s*[:=]\s*"?)([^",\s}]+)`)

func redactSensitive(s string) string {
	if s == "" {
		return s
	}
	return sensitiveKVPattern.ReplaceAllString(s, "${1}[REDACTED]")
}

func sanitizeErrorBody(s string) string {
	return redactSensitive(truncateText(s, maxErrorBodyBytes))
}

var (
	// ErrMissingConfig is returned when a required configuration field is empty.
	ErrMissingConfig = errors.New("yunexpress: missing required configuration")
	// ErrInvalidConfig is returned when a configuration value is malformed.
	ErrInvalidConfig = errors.New("yunexpress: invalid configuration")
	// ErrInvalidUpload is returned when a file upload request is incomplete.
	ErrInvalidUpload = errors.New("yunexpress: invalid upload request")
)

// APIError represents an error response from the YunExpress API gateway or a
// business-level failure in the response envelope.
type APIError struct {
	Op         string
	HTTPStatus int
	Code       string
	Message    string
	RequestID  string
	RawBody    string
}

// Error implements the error interface. It never includes request credentials.
func (e *APIError) Error() string {
	if e == nil {
		return "<nil>"
	}
	op := e.Op
	if op == "" {
		op = "request"
	}
	status := e.HTTPStatus
	msg := strings.TrimSpace(e.Message)
	if msg == "" {
		msg = http.StatusText(status)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "yunexpress: %s failed", op)
	meta := make([]string, 0, 3)
	if status != 0 {
		meta = append(meta, fmt.Sprintf("HTTP %d", status))
	}
	if e.Code != "" {
		meta = append(meta, "code "+e.Code)
	}
	if e.RequestID != "" {
		meta = append(meta, "request_id "+e.RequestID)
	}
	if len(meta) > 0 {
		fmt.Fprintf(&b, " (%s)", strings.Join(meta, ", "))
	}
	if msg != "" {
		fmt.Fprintf(&b, ": %s", msg)
	}
	return b.String()
}

// TokenInvalid reports whether the error is the gateway's invalid/expired
// access token error.
func (e *APIError) TokenInvalid() bool {
	return e != nil && e.Code == tokenInvalidCode
}

// IsTokenInvalid reports whether err wraps an APIError for an invalid token.
func IsTokenInvalid(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.TokenInvalid()
}

// AuthError represents a failure to obtain an OAuth2 access token.
type AuthError struct {
	HTTPStatus int
	Code       string
	Message    string
	RawBody    string
}

func (e *AuthError) Error() string {
	if e == nil {
		return "<nil>"
	}
	msg := strings.TrimSpace(e.Message)
	if msg == "" {
		msg = http.StatusText(e.HTTPStatus)
	}
	var b strings.Builder
	b.WriteString("yunexpress: fetch access token failed")
	meta := make([]string, 0, 2)
	if e.HTTPStatus != 0 {
		meta = append(meta, fmt.Sprintf("HTTP %d", e.HTTPStatus))
	}
	if e.Code != "" {
		meta = append(meta, "code "+e.Code)
	}
	if len(meta) > 0 {
		fmt.Fprintf(&b, " (%s)", strings.Join(meta, ", "))
	}
	if msg != "" {
		fmt.Fprintf(&b, ": %s", msg)
	}
	return b.String()
}

// DecodeError represents a failure to decode a successful HTTP response.
type DecodeError struct {
	Op         string
	HTTPStatus int
	Err        error
	Body       string
}

func (e *DecodeError) Error() string {
	if e == nil {
		return "<nil>"
	}
	op := e.Op
	if op == "" {
		op = "response"
	}
	return fmt.Sprintf("yunexpress: decode %s failed: %v", op, e.Err)
}

func (e *DecodeError) Unwrap() error { return e.Err }

// ResponseTooLargeError is returned when a response body exceeds the client's
// configured safety limit.
type ResponseTooLargeError struct {
	Op    string
	Limit int64
}

func (e *ResponseTooLargeError) Error() string {
	op := ""
	if e != nil {
		op = e.Op
	}
	if op != "" {
		return fmt.Sprintf("yunexpress: %s response exceeds limit of %d bytes", op, e.Limit)
	}
	return fmt.Sprintf("yunexpress: response exceeds limit of %d bytes", e.Limit)
}

func truncateText(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	// Avoid cutting in the middle of a UTF-8 rune.
	cut := max
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "...(truncated)"
}

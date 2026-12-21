package yunexpress

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestAPIErrorFormattingAndHelpers(t *testing.T) {
	apiErr := &APIError{
		Op:         "Direct.CreatePackage",
		HTTPStatus: http.StatusOK,
		Code:       tokenInvalidCode,
		Message:    "访问令牌无效或已过期",
		RequestID:  "req-1",
	}
	msg := apiErr.Error()
	for _, want := range []string{"Direct.CreatePackage", "HTTP 200", "code 0200401002", "request_id req-1", "访问令牌无效或已过期"} {
		if !strings.Contains(msg, want) {
			t.Errorf("Error() = %q, missing %q", msg, want)
		}
	}
	if !apiErr.TokenInvalid() {
		t.Error("TokenInvalid() = false")
	}
	if !IsTokenInvalid(apiErr) {
		t.Error("IsTokenInvalid() = false")
	}
	wrapped := errors.Join(errors.New("outer"), apiErr)
	if !IsTokenInvalid(wrapped) {
		t.Error("IsTokenInvalid(wrapped) = false")
	}
	if (&APIError{Code: "other"}).TokenInvalid() {
		t.Error("TokenInvalid() = true for other code")
	}
	if (&APIError{}).Error() == "" {
		t.Error("empty APIError returned empty string")
	}
	var nilErr *APIError
	if nilErr.Error() == "" {
		t.Error("nil APIError returned empty string")
	}
}

func TestOtherErrorFormatting(t *testing.T) {
	authErr := &AuthError{HTTPStatus: http.StatusUnauthorized, Code: "0200412002", Message: "bad secret"}
	if s := authErr.Error(); !strings.Contains(s, "0200412002") || !strings.Contains(s, "bad secret") {
		t.Fatalf("AuthError = %q", s)
	}
	if s := (&AuthError{HTTPStatus: http.StatusBadGateway}).Error(); !strings.Contains(s, "502") {
		t.Fatalf("AuthError empty message = %q", s)
	}
	dec := &DecodeError{Op: "Op", Err: errors.New("boom")}
	if !strings.Contains(dec.Error(), "boom") || !errors.Is(dec, dec.Err) {
		t.Fatalf("DecodeError = %q", dec.Error())
	}
	big := &ResponseTooLargeError{Op: "Op", Limit: 10}
	if !strings.Contains(big.Error(), "10") {
		t.Fatalf("ResponseTooLargeError = %q", big.Error())
	}
	if (&ResponseTooLargeError{Limit: 5}).Error() == "" {
		t.Fatal("ResponseTooLargeError empty op")
	}
	if !strings.Contains((&APIError{HTTPStatus: 500}).Error(), "500") {
		t.Fatal("missing status")
	}
}

func TestTruncateText(t *testing.T) {
	if got := truncateText("short", 10); got != "short" {
		t.Fatalf("truncateText(short) = %q", got)
	}
	if got := truncateText("0123456789abcdef", 5); got != "01234...(truncated)" {
		t.Fatalf("truncateText = %q", got)
	}
	// Multi-byte rune must not be split.
	in := "中文中文中文"
	got := truncateText(in, 4)
	if !strings.HasSuffix(got, "...(truncated)") {
		t.Fatalf("truncateText utf8 = %q", got)
	}
	for _, r := range got {
		if r == '\uFFFD' {
			t.Fatalf("truncateText produced replacement rune: %q", got)
		}
	}
}

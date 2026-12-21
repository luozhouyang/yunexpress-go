package yunexpress

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestRedactSensitive(t *testing.T) {
	raw := `{"token":"tok-abc","appSecret":"super-secret-value","sign":"sig+/=","msg":"bad"}`
	got := redactSensitive(raw)
	for _, leaked := range []string{"tok-abc", "super-secret-value", "sig+/="} {
		if strings.Contains(got, leaked) {
			t.Fatalf("redactSensitive leaked %q in %q", leaked, got)
		}
	}
	if !strings.Contains(got, "[REDACTED]") {
		t.Fatalf("redactSensitive = %q, want [REDACTED]", got)
	}
	if got := redactSensitive("访问令牌无效或已过期"); got != "访问令牌无效或已过期" {
		t.Fatalf("ordinary message changed: %q", got)
	}
}

func TestErrorRawBodyRedactsCredentials(t *testing.T) {
	c, _, _ := newSignedTestClient(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"code":"0200403101","message":"no permission","token":"tok-secret","appSecret":"super-secret-value"}`))
	})
	_, err := c.doJSON(context.Background(), "Test.Op", "/v1/test", struct{}{}, nil)
	apiErr, ok := err.(*APIError)
	if !ok {
		t.Fatalf("err = %T %v", err, err)
	}
	for _, leaked := range []string{"tok-secret", "super-secret-value"} {
		if strings.Contains(apiErr.RawBody, leaked) || strings.Contains(apiErr.Error(), leaked) {
			t.Fatalf("APIError leaked %q: %+v", leaked, apiErr)
		}
	}
	if !strings.Contains(apiErr.RawBody, "[REDACTED]") {
		t.Fatalf("RawBody = %q, want redaction marker", apiErr.RawBody)
	}
}

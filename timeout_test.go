package yunexpress

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRequestTimeoutAppliesWithCustomHTTPClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == tokenPath {
			_, _ = w.Write([]byte(tokenJSON("tok-1", 7200)))
			return
		}
		time.Sleep(200 * time.Millisecond)
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer srv.Close()
	cfg := validConfig()
	cfg.BaseURL = srv.URL
	cfg.FileBaseURL = srv.URL
	cfg.Timeout = 20 * time.Millisecond
	cfg.HTTPClient = &http.Client{} // no Timeout set on the custom client
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Do(context.Background(), RawRequest{Method: http.MethodGet, Path: "/v1/slow"})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
}

func TestWithAcceptLanguageEmptySuppressesHeader(t *testing.T) {
	c, captured, _ := newSignedTestClient(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
		_, _ = w.Write([]byte(`{"success":true}`))
	})
	c.cfg.AcceptLanguage = "zh-CN"
	if _, err := c.doQuery(context.Background(), "Test.Op", http.MethodGet, "/v1/test", nil, []CallOption{WithAcceptLanguage("")}); err != nil {
		t.Fatalf("doQuery: %v", err)
	}
	if got := (*captured)[0].Header.Get("Accept-Language"); got != "" {
		t.Fatalf("Accept-Language = %q, want header suppressed", got)
	}
}

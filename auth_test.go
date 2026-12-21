package yunexpress

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func newCoreTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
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
	return c
}

func tokenJSON(token string, expiresIn int64) string {
	return `{"accessToken":"` + token + `","expiresIn":` + jsonInt(expiresIn) + `}`
}

func jsonInt(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestEnsureToken_RequestAndCache(t *testing.T) {
	var tokenCalls int32
	var gotBody map[string]any
	var gotMethod, gotPath, gotContentType string
	c := newCoreTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != tokenPath {
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		atomic.AddInt32(&tokenCalls, 1)
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotContentType = r.Header.Get("Content-Type")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_, _ = w.Write([]byte(tokenJSON("tok-1", 7200)))
	})

	tok1, err := c.ensureToken(context.Background())
	if err != nil {
		t.Fatalf("ensureToken: %v", err)
	}
	tok2, err := c.ensureToken(context.Background())
	if err != nil {
		t.Fatalf("ensureToken 2: %v", err)
	}
	if tok1 != "tok-1" || tok2 != "tok-1" {
		t.Fatalf("tokens = %q, %q", tok1, tok2)
	}
	if got := atomic.LoadInt32(&tokenCalls); got != 1 {
		t.Fatalf("token calls = %d, want 1", got)
	}
	if gotMethod != http.MethodPost || gotPath != tokenPath {
		t.Fatalf("method/path = %s %s", gotMethod, gotPath)
	}
	if !strings.HasPrefix(gotContentType, "application/json") {
		t.Fatalf("Content-Type = %q", gotContentType)
	}
	wantBody := map[string]any{
		"grantType": "client_credentials",
		"appId":     "app-id",
		"appSecret": "super-secret-value",
		"sourceKey": "super-source-key",
	}
	for k, want := range wantBody {
		if gotBody[k] != want {
			t.Fatalf("token body[%q] = %v, want %v (body=%v)", k, gotBody[k], want, gotBody)
		}
	}
	if len(gotBody) != len(wantBody) {
		t.Fatalf("token body keys = %v", gotBody)
	}
}

func TestEnsureToken_SingleflightAcrossGoroutines(t *testing.T) {
	var tokenCalls int32
	c := newCoreTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&tokenCalls, 1)
		time.Sleep(30 * time.Millisecond)
		_, _ = w.Write([]byte(tokenJSON("shared-token", 7200)))
	})

	const n = 24
	var wg sync.WaitGroup
	errs := make(chan error, n)
	tokens := make(chan string, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tok, err := c.ensureToken(context.Background())
			if err != nil {
				errs <- err
				return
			}
			tokens <- tok
		}()
	}
	wg.Wait()
	close(errs)
	close(tokens)
	for err := range errs {
		t.Fatalf("ensureToken error: %v", err)
	}
	count := 0
	for tok := range tokens {
		count++
		if tok != "shared-token" {
			t.Fatalf("token = %q", tok)
		}
	}
	if count != n {
		t.Fatalf("got %d tokens, want %d", count, n)
	}
	if got := atomic.LoadInt32(&tokenCalls); got != 1 {
		t.Fatalf("token calls = %d, want 1", got)
	}
}

func TestEnsureToken_WaiterContextCancellation(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var closeOnce sync.Once
	unblock := func() { closeOnce.Do(func() { close(release) }) }
	t.Cleanup(unblock)

	c := newCoreTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		_, _ = w.Write([]byte(tokenJSON("delayed-token", 7200)))
	})

	firstDone := make(chan error, 1)
	go func() {
		_, err := c.ensureToken(context.Background())
		firstDone <- err
	}()
	<-started

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := c.ensureToken(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("waiter err = %v, want DeadlineExceeded", err)
	}
	unblock()
	if err := <-firstDone; err != nil {
		t.Fatalf("first ensureToken: %v", err)
	}
}

func TestEnsureToken_RefreshBeforeExpiry(t *testing.T) {
	var tokenCalls int32
	c := newCoreTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&tokenCalls, 1)
		_, _ = w.Write([]byte(tokenJSON("tok-"+jsonInt(int64(n)), 120)))
	})
	now := time.UnixMilli(1700000000000)
	c.now = func() time.Time { return now }

	tok, err := c.ensureToken(context.Background())
	if err != nil || tok != "tok-1" {
		t.Fatalf("first token = %q err = %v", tok, err)
	}
	now = now.Add(59 * time.Second)
	tok, err = c.ensureToken(context.Background())
	if err != nil || tok != "tok-1" {
		t.Fatalf("cached token = %q err = %v", tok, err)
	}
	if got := atomic.LoadInt32(&tokenCalls); got != 1 {
		t.Fatalf("token calls after 59s = %d, want 1", got)
	}
	now = now.Add(2 * time.Second)
	tok, err = c.ensureToken(context.Background())
	if err != nil || tok != "tok-2" {
		t.Fatalf("refreshed token = %q err = %v", tok, err)
	}
	if got := atomic.LoadInt32(&tokenCalls); got != 2 {
		t.Fatalf("token calls after expiry = %d, want 2", got)
	}
}

func TestEnsureToken_SmallExpiresInUsesHalfTTL(t *testing.T) {
	var tokenCalls int32
	c := newCoreTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&tokenCalls, 1)
		_, _ = w.Write([]byte(tokenJSON("tok-"+jsonInt(int64(n)), 40)))
	})
	c.cfg.TokenRefreshSkew = 60 * time.Second
	now := time.UnixMilli(1700000000000)
	c.now = func() time.Time { return now }

	if _, err := c.ensureToken(context.Background()); err != nil {
		t.Fatal(err)
	}
	now = now.Add(19 * time.Second)
	tok, err := c.ensureToken(context.Background())
	if err != nil || tok != "tok-1" {
		t.Fatalf("token at 19s = %q err = %v", tok, err)
	}
	now = now.Add(2 * time.Second)
	tok, err = c.ensureToken(context.Background())
	if err != nil || tok != "tok-2" {
		t.Fatalf("token at 21s = %q err = %v", tok, err)
	}
}

func TestEnsureToken_Errors(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		body       string
		wantCode   string
		wantMsgSub string
	}{
		{
			name:       "http error envelope",
			status:     http.StatusUnauthorized,
			body:       `{"code":"0200412002","message":"应用ID或应用秘钥错误"}`,
			wantCode:   "0200412002",
			wantMsgSub: "应用ID",
		},
		{
			name:       "missing access token",
			status:     http.StatusOK,
			body:       `{"expiresIn":7200}`,
			wantMsgSub: "accessToken",
		},
		{
			name:       "missing expires in",
			status:     http.StatusOK,
			body:       `{"accessToken":"tok","expiresIn":0}`,
			wantMsgSub: "expiresIn",
		},
		{
			name:       "invalid json",
			status:     http.StatusOK,
			body:       `not-json`,
			wantMsgSub: "decode",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newCoreTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			})
			_, err := c.ensureToken(context.Background())
			if err == nil {
				t.Fatal("expected error")
			}
			var authErr *AuthError
			if !errors.As(err, &authErr) {
				t.Fatalf("err type = %T, want *AuthError: %v", err, err)
			}
			if authErr.HTTPStatus != tt.status {
				t.Fatalf("status = %d, want %d", authErr.HTTPStatus, tt.status)
			}
			if tt.wantCode != "" && authErr.Code != tt.wantCode {
				t.Fatalf("code = %q, want %q", authErr.Code, tt.wantCode)
			}
			if tt.wantMsgSub != "" && !strings.Contains(authErr.Message, tt.wantMsgSub) {
				t.Fatalf("message = %q, want substring %q", authErr.Message, tt.wantMsgSub)
			}
			if strings.Contains(authErr.Error(), "super-secret") {
				t.Fatalf("secret leaked in %q", authErr.Error())
			}
		})
	}
}

func TestInvalidateTokenMatchesOnlyGivenToken(t *testing.T) {
	var tokenCalls int32
	c := newCoreTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&tokenCalls, 1)
		_, _ = w.Write([]byte(tokenJSON("tok-"+jsonInt(int64(n)), 7200)))
	})
	tok, err := c.ensureToken(context.Background())
	if err != nil || tok != "tok-1" {
		t.Fatalf("token = %q err = %v", tok, err)
	}
	c.invalidateToken("other-token")
	tok, err = c.ensureToken(context.Background())
	if err != nil || tok != "tok-1" {
		t.Fatalf("token after unrelated invalidation = %q err = %v", tok, err)
	}
	c.invalidateToken("tok-1")
	tok, err = c.ensureToken(context.Background())
	if err != nil || tok != "tok-2" {
		t.Fatalf("token after invalidation = %q err = %v", tok, err)
	}
}

package yunexpress

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestEnsureToken_LeaderCancellationDoesNotFailWaiter(t *testing.T) {
	var calls int32
	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(releaseFirst) }) }
	t.Cleanup(unblock)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		if n == 1 {
			close(firstStarted)
			<-releaseFirst
			_, _ = w.Write([]byte(tokenJSON("tok-first", 7200)))
			return
		}
		_, _ = w.Write([]byte(tokenJSON("tok-second", 7200)))
	}))
	defer srv.Close()
	cfg := validConfig()
	cfg.BaseURL = srv.URL
	cfg.FileBaseURL = srv.URL
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	leaderCtx, cancelLeader := context.WithCancel(context.Background())
	leaderDone := make(chan error, 1)
	go func() {
		_, err := c.ensureToken(leaderCtx)
		leaderDone <- err
	}()
	<-firstStarted

	// Start a waiter and give it time to join the in-flight token request.
	waiterDone := make(chan error, 1)
	waiterToken := make(chan string, 1)
	go func() {
		tok, err := c.ensureToken(context.Background())
		if err != nil {
			waiterDone <- err
			return
		}
		waiterToken <- tok
		waiterDone <- nil
	}()
	time.Sleep(25 * time.Millisecond)

	cancelLeader()
	if err := <-leaderDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("leader err = %v, want context.Canceled", err)
	}
	unblock()
	if err := <-waiterDone; err != nil {
		t.Fatalf("waiter failed after leader cancellation: %v", err)
	}
	select {
	case tok := <-waiterToken:
		if !strings.HasPrefix(tok, "tok-") {
			t.Fatalf("waiter token = %q", tok)
		}
	case <-time.After(time.Second):
		t.Fatal("waiter did not return a token")
	}
	if got := atomic.LoadInt32(&calls); got < 2 {
		t.Fatalf("token calls = %d, want at least 2 (leader canceled + waiter retry)", got)
	}
}

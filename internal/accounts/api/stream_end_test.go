package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const streamEndWait = time.Second

func mountOpenStream(fx *fixture) {
	fx.mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
}

func TestOpenEventStreamEndsWhenTheSessionIsSignedOut(t *testing.T) {
	fx := newFixture(t, false, testOwner)
	mountOpenStream(fx)
	srv := httptest.NewServer(fx.root)
	t.Cleanup(srv.Close)
	cookie := fx.sessionCookie(t, testOwner, testNow)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	stream := newRequestTo(t, ctx, srv.URL+"/api/events", cookie)
	resp, err := srv.Client().Do(stream)
	if err != nil {
		t.Fatalf("open stream: %v", err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	logout := newRequestTo(t, context.Background(), srv.URL+"/auth/logout", cookie)
	logout.Method = http.MethodPost
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if _, err := noRedirect.Do(logout); err != nil {
		t.Fatalf("logout: %v", err)
	}

	ended := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		close(ended)
	}()
	select {
	case <-ended:
	case <-time.After(streamEndWait):
		t.Fatal("the event stream outlived the sign-out")
	}
}

func newRequestTo(t *testing.T, ctx context.Context, url string, cookie *http.Cookie) *http.Request {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, strings.NewReader(""))
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(cookie)
	return req
}

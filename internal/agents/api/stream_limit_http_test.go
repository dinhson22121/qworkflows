package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const testOwnerEmail = "owner@example.com"

func withOwner(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(web.WithAccount(r.Context(), web.Account{Email: testOwnerEmail})))
	})
}

type openResult struct {
	resp *http.Response
	err  error
}

func startEventsRequest(client *http.Client, req *http.Request) chan openResult {
	out := make(chan openResult, 1)
	go func() {
		resp, err := client.Do(req)
		out <- openResult{resp: resp, err: err}
	}()
	return out
}

func TestEventsRefusesStreamBeyondTheLimitPerUser(t *testing.T) {
	events := newFakeEvents()
	srv := httptest.NewServer(withOwner(newTestHandler(t, streamDeps(events, nil))))
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	client := srv.Client()
	newRequest := func() *http.Request {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/events", nil)
		if err != nil {
			t.Fatal(err)
		}
		return req
	}

	for i := range maxStreamsPerUser {
		pending := startEventsRequest(client, newRequest())
		<-events.subscribed
		select {
		case open := <-pending:
			if open.err != nil || open.resp.StatusCode != http.StatusOK {
				t.Fatalf("stream %d: err %v, status %v; want 200", i+1, open.err, open.resp)
			}
			t.Cleanup(func() { _ = open.resp.Body.Close() })
		case <-time.After(testStreamTimeout):
			t.Fatalf("stream %d did not open", i+1)
		}
	}

	refused := startEventsRequest(client, newRequest())
	select {
	case res := <-refused:
		if res.err != nil || res.resp.StatusCode != http.StatusTooManyRequests {
			t.Fatalf("stream %d: err %v; want 429", maxStreamsPerUser+1, res.err)
		}
		_ = res.resp.Body.Close()
	case <-time.After(testStreamTimeout):
		t.Fatal("refused stream did not answer")
	}
}

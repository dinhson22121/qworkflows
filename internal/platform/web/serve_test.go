package web

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func listenLocal(t *testing.T) net.Listener {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return l
}

const clientWait = 3 * time.Second

func TestNewServerSetsAllTimeouts(t *testing.T) {
	s := NewServer("127.0.0.1:0", http.NewServeMux())

	if s.ReadHeaderTimeout == 0 || s.ReadTimeout == 0 || s.WriteTimeout == 0 || s.IdleTimeout == 0 {
		t.Fatalf("timeouts not all set: %+v", s)
	}
}

func getBody(url string, out chan<- string) {
	resp, err := http.Get(url)
	if err != nil {
		out <- "error: " + err.Error()
		return
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	out <- string(b)
}

func TestServeWaitsForInflightRequestsBeforeReturning(t *testing.T) {
	listener := listenLocal(t)
	started := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("/slow", func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		time.Sleep(200 * time.Millisecond)
		_, _ = io.WriteString(w, "done")
	})
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- ServeListener(ctx, NewServer("", mux), listener, 5*time.Second) }()
	body := make(chan string, 1)
	go getBody("http://"+listener.Addr().String()+"/slow", body)
	<-started

	cancel()
	err := <-served

	if err != nil {
		t.Fatalf("ServeListener() error = %v", err)
	}
	select {
	case got := <-body:
		if got != "done" {
			t.Fatalf("in-flight response = %q, want done", got)
		}
	case <-time.After(clientWait):
		t.Fatal("in-flight request did not complete")
	}
}

func TestServeForceClosesConnectionsWhenShutdownTimesOut(t *testing.T) {
	listener := listenLocal(t)
	started := make(chan struct{})
	release := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("/hang", func(http.ResponseWriter, *http.Request) {
		close(started)
		<-release
	})
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- ServeListener(ctx, NewServer("", mux), listener, 50*time.Millisecond) }()
	body := make(chan string, 1)
	go getBody("http://"+listener.Addr().String()+"/hang", body)
	<-started

	cancel()
	err := <-served
	close(release)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("ServeListener() error = %v, want deadline exceeded", err)
	}
	select {
	case got := <-body:
		if !strings.HasPrefix(got, "error:") {
			t.Fatalf("client body = %q, want connection error after force close", got)
		}
	case <-time.After(clientWait):
		t.Fatal("client was not disconnected by force close")
	}
}

func TestServeReturnsListenError(t *testing.T) {
	listener := listenLocal(t)

	err := Serve(context.Background(), NewServer(listener.Addr().String(), http.NewServeMux()), time.Second)

	if err == nil {
		t.Fatal("Serve() error = nil, want address in use error")
	}
}

func TestServeListenerStopsShutdownWatcherWhenServeFailsEarly(t *testing.T) {
	listener := listenLocal(t)
	_ = listener.Close()
	done := make(chan error, 1)

	go func() {
		done <- ServeListener(context.Background(), NewServer("", http.NewServeMux()), listener, time.Second)
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("ServeListener() error = nil, want error from closed listener")
		}
	case <-time.After(clientWait):
		t.Fatal("ServeListener did not return after serve failure")
	}
}

func TestServeStopsOnContextCancelThroughAddress(t *testing.T) {
	l := listenLocal(t)
	addr := l.Addr().String()
	_ = l.Close()
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- Serve(ctx, NewServer(addr, http.NewServeMux()), time.Second) }()
	time.Sleep(100 * time.Millisecond)

	cancel()

	select {
	case err := <-served:
		if err != nil {
			t.Fatalf("Serve() error = %v", err)
		}
	case <-time.After(clientWait):
		t.Fatal("Serve did not stop after cancel")
	}
}

func TestRenderLogsTemplateExecutionErrors(t *testing.T) {
	files := fstest.MapFS{
		"layout.html": {Data: []byte(`{{define "layout"}}{{template "content" .}}{{end}}`)},
		"bad.html":    {Data: []byte(`{{define "content"}}{{.Missing}}{{end}}`)},
	}
	renderer, err := NewRenderer(files, nil)
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)
	rec := httptest.NewRecorder()

	renderer.Render(rec, http.StatusOK, "bad.html", struct{}{})

	if rec.Code != http.StatusInternalServerError || !strings.Contains(logs.String(), "render bad.html") {
		t.Fatalf("status=%d logs=%q", rec.Code, logs.String())
	}
}

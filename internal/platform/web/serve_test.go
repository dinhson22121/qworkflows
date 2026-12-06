package web

import (
	"bytes"
	"context"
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

func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func TestNewServerSetsAllTimeouts(t *testing.T) {
	s := NewServer("127.0.0.1:0", http.NewServeMux())

	if s.ReadHeaderTimeout == 0 || s.ReadTimeout == 0 || s.WriteTimeout == 0 || s.IdleTimeout == 0 {
		t.Fatalf("timeouts not all set: %+v", s)
	}
}

func TestServeWaitsForInflightRequestsBeforeReturning(t *testing.T) {
	addr := freeAddr(t)
	started := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("/slow", func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		time.Sleep(300 * time.Millisecond)
		_, _ = io.WriteString(w, "done")
	})
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- Serve(ctx, NewServer(addr, mux), 5*time.Second) }()
	body := make(chan string, 1)
	go func() {
		var resp *http.Response
		var err error
		for range 50 {
			if resp, err = http.Get("http://" + addr + "/slow"); err == nil {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if err != nil {
			body <- err.Error()
			return
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		body <- string(b)
	}()
	<-started

	cancel()
	err := <-served

	if err != nil {
		t.Fatalf("Serve() error = %v", err)
	}
	select {
	case got := <-body:
		if got != "done" {
			t.Fatalf("in-flight response = %q, want done", got)
		}
	default:
		t.Fatal("Serve returned before the in-flight request finished")
	}
}

func TestServeReturnsShutdownTimeoutError(t *testing.T) {
	addr := freeAddr(t)
	started := make(chan struct{})
	release := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("/hang", func(http.ResponseWriter, *http.Request) {
		close(started)
		<-release
	})
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- Serve(ctx, NewServer(addr, mux), 50*time.Millisecond) }()
	go func() {
		for range 50 {
			if resp, err := http.Get("http://" + addr + "/hang"); err == nil {
				resp.Body.Close()
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	<-started

	cancel()
	err := <-served
	close(release)

	if err == nil {
		t.Fatal("Serve() error = nil, want shutdown timeout error")
	}
}

func TestServeReturnsListenError(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	err = Serve(context.Background(), NewServer(l.Addr().String(), http.NewServeMux()), time.Second)

	if err == nil {
		t.Fatal("Serve() error = nil, want address in use error")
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

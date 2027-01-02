package api

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/remote/application"
	"github.com/dinhson22121/qworkflows/internal/remote/domain"
	"github.com/dinhson22121/qworkflows/internal/remote/infrastructure"
	pkcs12 "software.sslmate.com/src/go-pkcs12"
)

const (
	testHost       = "home.example.net"
	testOrigin     = "https://home.example.net"
	waitForListen  = 3 * time.Second
	requestTimeout = 5 * time.Second
)

type captureAudit struct {
	mu     sync.Mutex
	events []string
}

func (c *captureAudit) Record(event, _, _ string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.events = append(c.events, event)
}

type fixture struct {
	t         *testing.T
	dir       string
	service   *application.Service
	authority *infrastructure.Authority
	tracker   *Tracker
	addr      string
	logs      *logCapture
	audit     *captureAudit
}

type logCapture struct {
	mu    sync.Mutex
	lines []string
}

func (l *logCapture) logf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}

func testRoutes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	mux.HandleFunc("POST /write", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "written") })
	mux.HandleFunc("GET /stream", streamHandler)
	mux.HandleFunc("GET /devices", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "page") })
	mux.HandleFunc("GET /", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "root") })
	return mux
}

func streamHandler(w http.ResponseWriter, r *http.Request) {
	flusher, _ := w.(http.Flusher)
	for {
		if _, err := io.WriteString(w, "tick\n"); err != nil {
			return
		}
		flusher.Flush()
		select {
		case <-r.Context().Done():
			return
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func startFixture(t *testing.T, limits Limits) *fixture {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "remote")
	store, err := infrastructure.OpenStore(dir)
	if err != nil {
		t.Fatalf("OpenStore() error = %v", err)
	}
	authority := infrastructure.NewAuthority(store, time.Now)
	audit := &captureAudit{}
	service := application.NewService(store, authority, audit, time.Now)
	if err := service.Open(testHost); err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	tracker := NewTracker()
	service.OnChange(tracker.CloseFor)
	logs := &logCapture{}
	addr := freeAddr(t)
	gate := NewGate(GateOptions{Service: service, Host: testHost, Origin: testOrigin, Now: time.Now, Next: testRoutes()})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() {
		_ = Serve(ctx, ServerOptions{Addr: addr, Service: service, Handler: gate, Limits: limits, Tracker: tracker, Logf: logs.logf, Now: time.Now})
	}()
	waitListening(t, addr)
	return &fixture{t: t, dir: dir, service: service, authority: authority, tracker: tracker, addr: addr, logs: logs, audit: audit}
}

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func waitListening(t *testing.T, addr string) {
	t.Helper()
	deadline := time.Now().Add(waitForListen)
	for time.Now().Before(deadline) {
		conn, err := net.Dial("tcp", addr)
		if err == nil {
			_ = conn.Close()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("listener %s did not start", addr)
}

func (f *fixture) enroll(name string, access domain.Access) (tls.Certificate, domain.Device) {
	f.t.Helper()
	added, err := f.service.AddDevice(name, access, domain.KindOther)
	if err != nil {
		f.t.Fatalf("AddDevice() error = %v", err)
	}
	device := added.Device
	file, err := f.service.ReadDownload(added.Token, added.Files[0])
	if err != nil {
		f.t.Fatalf("ReadDownload() error = %v", err)
	}
	key, leaf, _, err := pkcs12.DecodeChain(file.Content, added.Password)
	if err != nil {
		f.t.Fatalf("DecodeChain() error = %v", err)
	}
	return tls.Certificate{Certificate: [][]byte{leaf.Raw}, PrivateKey: key, Leaf: leaf}, device
}

func (f *fixture) serverRoots() *x509.CertPool {
	f.t.Helper()
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(f.authority.ServerCAPEM()) {
		f.t.Fatal("server CA PEM not parsed")
	}
	return pool
}

func (f *fixture) tlsConfig(cert *tls.Certificate) *tls.Config {
	config := &tls.Config{RootCAs: f.serverRoots(), ServerName: testHost, MinVersion: tls.VersionTLS13}
	if cert != nil {
		config.Certificates = []tls.Certificate{*cert}
	}
	return config
}

func (f *fixture) client(cert *tls.Certificate) *http.Client {
	f.t.Helper()
	transport := &http.Transport{TLSClientConfig: f.tlsConfig(cert), ForceAttemptHTTP2: true}
	transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, f.addr)
	}
	f.t.Cleanup(transport.CloseIdleConnections)
	return &http.Client{Transport: transport, Timeout: requestTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (f *fixture) do(client *http.Client, method, path string, mutate func(*http.Request)) (int, string) {
	f.t.Helper()
	req, err := http.NewRequest(method, "https://"+testHost+path, nil)
	if err != nil {
		f.t.Fatalf("NewRequest() error = %v", err)
	}
	if mutate != nil {
		mutate(req)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

func (f *fixture) handshake(config *tls.Config) error {
	f.t.Helper()
	probe := config.Clone()
	probe.NextProtos = []string{"http/1.1"}
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: requestTimeout}, "tcp", f.addr, probe)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(requestTimeout))
	if _, err := io.WriteString(conn, "GET /health HTTP/1.1\r\nHost: "+testHost+"\r\nConnection: close\r\n\r\n"); err != nil {
		return err
	}
	status := make([]byte, len("HTTP/1.1 "))
	if _, err := io.ReadFull(conn, status); err != nil {
		return err
	}
	if string(status) != "HTTP/1.1 " {
		return fmt.Errorf("unexpected reply %q", status)
	}
	return nil
}

func withOrigin(origin string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set("Origin", origin) }
}

package api

import (
	"context"
	"crypto/tls"
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/dinhson22121/qworkflows/internal/platform/web"
	"github.com/dinhson22121/qworkflows/internal/remote/application"
)

const (
	shutdownTimeout = 10 * time.Second
	logInterval     = time.Minute
	maxLogKeys      = 256
	maxLogLines     = 30
)

type trackedConn struct {
	fingerprint string
	expiry      *time.Timer
}

type Tracker struct {
	mu      sync.Mutex
	byPrint map[string]map[net.Conn]struct{}
	byConn  map[net.Conn]trackedConn
}

func NewTracker() *Tracker {
	return &Tracker{byPrint: map[string]map[net.Conn]struct{}{}, byConn: map[net.Conn]trackedConn{}}
}

func (t *Tracker) track(fingerprint string, conn net.Conn, notAfter time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.byConn[conn]; ok {
		return
	}
	if t.byPrint[fingerprint] == nil {
		t.byPrint[fingerprint] = map[net.Conn]struct{}{}
	}
	t.byPrint[fingerprint][conn] = struct{}{}
	entry := trackedConn{fingerprint: fingerprint}
	entry.expiry = time.AfterFunc(time.Until(notAfter), func() { _ = conn.Close() })
	t.byConn[conn] = entry
}

func (t *Tracker) forget(conn net.Conn) {
	t.mu.Lock()
	defer t.mu.Unlock()
	entry, ok := t.byConn[conn]
	if !ok {
		return
	}
	entry.expiry.Stop()
	delete(t.byConn, conn)
	delete(t.byPrint[entry.fingerprint], conn)
	if len(t.byPrint[entry.fingerprint]) == 0 {
		delete(t.byPrint, entry.fingerprint)
	}
}

func (t *Tracker) CloseFor(fingerprint string) {
	t.mu.Lock()
	conns := make([]net.Conn, 0, len(t.byPrint[fingerprint]))
	for conn := range t.byPrint[fingerprint] {
		conns = append(conns, conn)
	}
	t.mu.Unlock()
	for _, conn := range conns {
		_ = conn.Close()
	}
}

type ServerOptions struct {
	Addr    string
	Service *application.Service
	Handler http.Handler
	Limits  Limits
	Tracker *Tracker
	Logf    func(format string, args ...any)
	Now     func() time.Time
	Ready   func()
}

func Serve(ctx context.Context, opts ServerOptions) error {
	listener, err := net.Listen("tcp", opts.Addr)
	if err != nil {
		return err
	}
	logs := newThrottledLog(opts.Logf, opts.Now)
	guarded := newGuardedListener(listener, NewTLSConfig(opts.Service, opts.Now), opts.Limits, logs.record)
	guarded.start()
	if opts.Ready != nil {
		opts.Ready()
	}
	server := web.NewServer(opts.Addr, opts.Handler)
	server.ConnState = connStateHook(opts.Tracker, guarded)
	return web.ServeListener(ctx, server, guarded, shutdownTimeout)
}

func connStateHook(tracker *Tracker, guarded *guardedListener) func(net.Conn, http.ConnState) {
	return func(conn net.Conn, state http.ConnState) {
		switch state {
		case http.StateActive, http.StateIdle:
			trackPeer(tracker, conn)
		case http.StateClosed, http.StateHijacked:
			tracker.forget(conn)
			guarded.Forget(conn)
		}
	}
}

func trackPeer(tracker *Tracker, conn net.Conn) {
	tlsConn, ok := conn.(*tls.Conn)
	if !ok {
		return
	}
	state := tlsConn.ConnectionState()
	if len(state.PeerCertificates) == 0 {
		return
	}
	if fingerprint, ok := PeerFingerprint(&state); ok {
		tracker.track(fingerprint, conn, state.PeerCertificates[0].NotAfter)
	}
}

type throttledLog struct {
	mu          sync.Mutex
	last        map[string]time.Time
	windowStart time.Time
	lines       int
	omitted     int
	logf        func(format string, args ...any)
	now         func() time.Time
}

func newThrottledLog(logf func(format string, args ...any), now func() time.Time) *throttledLog {
	if logf == nil {
		logf = log.Printf
	}
	return &throttledLog{last: map[string]time.Time{}, logf: logf, now: now}
}

func (t *throttledLog) record(source, reason string) {
	key := source + "|" + reason
	t.mu.Lock()
	now := t.now()
	t.rollWindow(now)
	if previous, ok := t.last[key]; ok && now.Sub(previous) < logInterval {
		t.mu.Unlock()
		return
	}
	if len(t.last) >= maxLogKeys {
		t.last = map[string]time.Time{}
	}
	t.last[key] = now
	if t.lines >= maxLogLines {
		t.omitted++
		t.mu.Unlock()
		return
	}
	t.lines++
	t.mu.Unlock()
	t.logf("remote tls from %s refused: %s", source, reason)
}

func (t *throttledLog) rollWindow(now time.Time) {
	if now.Sub(t.windowStart) < logInterval {
		return
	}
	if t.omitted > 0 {
		t.logf("remote tls: %d more lines left out in the last minute", t.omitted)
	}
	t.windowStart = now
	t.lines = 0
	t.omitted = 0
}

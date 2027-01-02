package api

import (
	"context"
	"crypto/tls"
	"net"
	"sync"
	"time"
)

const (
	pendingTotal        = 64
	pendingPerSource    = 8
	admittedTotal       = 64
	admittedPerDevice   = 16
	handshakeTimeout    = 5 * time.Second
	acceptRetryDelay    = 10 * time.Millisecond
	sourceIPv6PrefixLen = 64
	ipv6PrefixLen       = 128
)

type Limits struct {
	PendingTotal      int
	PendingPerSource  int
	AdmittedTotal     int
	AdmittedPerDevice int
	HandshakeTimeout  time.Duration
}

var DefaultLimits = Limits{
	PendingTotal:      pendingTotal,
	PendingPerSource:  pendingPerSource,
	AdmittedTotal:     admittedTotal,
	AdmittedPerDevice: admittedPerDevice,
	HandshakeTimeout:  handshakeTimeout,
}

type guardedListener struct {
	inner  net.Listener
	config *tls.Config
	limits Limits
	logf   func(source, reason string)

	mu           sync.Mutex
	pending      map[net.Conn]string
	pendingBySrc map[string]int
	admitted     map[net.Conn]string
	admittedByFP map[string]int
	ready        chan net.Conn
	done         chan struct{}
	closeOnce    sync.Once
}

func newGuardedListener(inner net.Listener, config *tls.Config, limits Limits, logf func(source, reason string)) *guardedListener {
	return &guardedListener{
		inner:        inner,
		config:       config,
		limits:       limits,
		logf:         logf,
		pending:      map[net.Conn]string{},
		pendingBySrc: map[string]int{},
		admitted:     map[net.Conn]string{},
		admittedByFP: map[string]int{},
		ready:        make(chan net.Conn),
		done:         make(chan struct{}),
	}
}

func (g *guardedListener) start() {
	go g.acceptLoop()
}

func (g *guardedListener) acceptLoop() {
	for {
		raw, err := g.inner.Accept()
		if err != nil {
			if g.isClosed() {
				return
			}
			time.Sleep(acceptRetryDelay)
			continue
		}
		source := sourceKey(raw.RemoteAddr())
		if !g.reservePending(raw, source) {
			_ = raw.Close()
			continue
		}
		go g.handshake(raw, source)
	}
}

func (g *guardedListener) handshake(raw net.Conn, source string) {
	conn := tls.Server(raw, g.config)
	ctx, cancel := context.WithTimeout(context.Background(), g.limits.HandshakeTimeout)
	err := conn.HandshakeContext(ctx)
	cancel()
	g.releasePending(raw)
	if err != nil {
		g.logf(source, err.Error())
		_ = conn.Close()
		return
	}
	if !g.admit(conn) {
		_ = conn.Close()
		return
	}
	select {
	case g.ready <- conn:
	case <-g.done:
		g.Forget(conn)
		_ = conn.Close()
	}
}

func (g *guardedListener) Accept() (net.Conn, error) {
	select {
	case conn := <-g.ready:
		return conn, nil
	case <-g.done:
		return nil, net.ErrClosed
	}
}

func (g *guardedListener) Close() error {
	g.closeOnce.Do(func() { close(g.done) })
	return g.inner.Close()
}

func (g *guardedListener) Addr() net.Addr {
	return g.inner.Addr()
}

func (g *guardedListener) isClosed() bool {
	select {
	case <-g.done:
		return true
	default:
		return false
	}
}

func (g *guardedListener) reservePending(conn net.Conn, source string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.pending) >= g.limits.PendingTotal || g.pendingBySrc[source] >= g.limits.PendingPerSource {
		return false
	}
	g.pending[conn] = source
	g.pendingBySrc[source]++
	return true
}

func (g *guardedListener) releasePending(conn net.Conn) {
	g.mu.Lock()
	defer g.mu.Unlock()
	source, ok := g.pending[conn]
	if !ok {
		return
	}
	delete(g.pending, conn)
	g.pendingBySrc[source]--
	if g.pendingBySrc[source] == 0 {
		delete(g.pendingBySrc, source)
	}
}

func (g *guardedListener) admit(conn *tls.Conn) bool {
	state := conn.ConnectionState()
	fingerprint, ok := PeerFingerprint(&state)
	if !ok {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.admitted) >= g.limits.AdmittedTotal || g.admittedByFP[fingerprint] >= g.limits.AdmittedPerDevice {
		return false
	}
	g.admitted[conn] = fingerprint
	g.admittedByFP[fingerprint]++
	return true
}

func (g *guardedListener) Forget(conn net.Conn) {
	g.mu.Lock()
	defer g.mu.Unlock()
	fingerprint, ok := g.admitted[conn]
	if !ok {
		return
	}
	delete(g.admitted, conn)
	g.admittedByFP[fingerprint]--
	if g.admittedByFP[fingerprint] == 0 {
		delete(g.admittedByFP, fingerprint)
	}
}

func sourceKey(addr net.Addr) string {
	tcp, ok := addr.(*net.TCPAddr)
	if !ok || tcp.IP == nil {
		return addr.String()
	}
	if v4 := tcp.IP.To4(); v4 != nil {
		return v4.String()
	}
	return tcp.IP.Mask(net.CIDRMask(sourceIPv6PrefixLen, ipv6PrefixLen)).String() + "/64"
}

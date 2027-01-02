package api

import (
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestGateRefusesRequestWithoutPeerCertificate(t *testing.T) {
	f := startFixture(t, DefaultLimits)
	gate := NewGate(GateOptions{Service: f.service, Host: testHost, Origin: testOrigin, Now: time.Now, Next: testRoutes()})
	rec := httptest.NewRecorder()

	gate.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "https://"+testHost+"/health", nil))

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestVerifyConnectionRefusesEmptyAndNonClientCertificates(t *testing.T) {
	f := startFixture(t, DefaultLimits)
	config := NewTLSConfig(f.service, time.Now)

	if err := config.VerifyConnection(tls.ConnectionState{}); err == nil {
		t.Fatal("empty connection state accepted")
	}
	serverCert, err := f.service.ServerCertificate()
	if err != nil {
		t.Fatalf("ServerCertificate() error = %v", err)
	}
	state := tls.ConnectionState{PeerCertificates: []*x509.Certificate{serverCert.Leaf}}
	if err := config.VerifyConnection(state); err == nil {
		t.Fatal("server leaf accepted as client")
	}
}

func TestPeerFingerprintHandlesMissingState(t *testing.T) {
	if _, ok := PeerFingerprint(nil); ok {
		t.Fatal("nil state has a fingerprint")
	}
	if _, ok := PeerFingerprint(&tls.ConnectionState{}); ok {
		t.Fatal("state without peer has a fingerprint")
	}
}

func TestGuardedListenerAcceptReturnsClosedAfterClose(t *testing.T) {
	inner, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	guarded := newGuardedListener(inner, &tls.Config{}, DefaultLimits, func(string, string) {})
	guarded.start()

	if err := guarded.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	_ = guarded.Close()
	_, err = guarded.Accept()

	if err == nil || guarded.Addr() == nil {
		t.Fatalf("Accept() after Close error = %v", err)
	}
}

func TestSourceKeyForIPv4AndUnknownAddress(t *testing.T) {
	if got := sourceKey(&net.TCPAddr{IP: net.ParseIP("203.0.113.9")}); got != "203.0.113.9" {
		t.Fatalf("IPv4 key = %q", got)
	}
	if got := sourceKey(&net.UDPAddr{IP: net.ParseIP("203.0.113.9"), Port: 1}); got == "" {
		t.Fatal("unknown address has no key")
	}
}

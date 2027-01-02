package api

import (
	"crypto/tls"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/remote/domain"
)

func pendingLimits() Limits {
	return Limits{PendingTotal: 4, PendingPerSource: 4, AdmittedTotal: 8, AdmittedPerDevice: 8, HandshakeTimeout: time.Second}
}

func TestConnectedDeviceKeepsWorkingWhilePendingBudgetIsFull(t *testing.T) {
	f := startFixture(t, pendingLimits())
	cert, _ := f.enroll("Laptop", domain.AccessWrite)
	client := f.client(&cert)
	if status, _ := f.do(client, "GET", "/health", nil); status != 200 {
		t.Fatalf("first request = %d", status)
	}
	holders := make([]net.Conn, 0, 4)
	for range 4 {
		holders = append(holders, dialRaw(t, f.addr))
	}
	defer func() {
		for _, h := range holders {
			_ = h.Close()
		}
	}()

	status, body := f.do(client, "GET", "/health", nil)

	if status != 200 || body != "ok" {
		t.Fatalf("connected device refused while pending budget full: %d %q", status, body)
	}
}

func TestNewDeviceConnectsAsPendingSlotsFreeUp(t *testing.T) {
	f := startFixture(t, pendingLimits())
	cert, _ := f.enroll("Laptop", domain.AccessWrite)
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go refillPending(f.addr, stop, &wg)
	defer func() {
		close(stop)
		wg.Wait()
	}()

	deadline := time.Now().Add(8 * time.Second)
	var err error
	for time.Now().Before(deadline) {
		if err = f.handshake(f.tlsConfig(&cert)); err == nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("device never connected while the budget was refilled: %v", err)
}

func refillPending(addr string, stop <-chan struct{}, wg *sync.WaitGroup) {
	defer wg.Done()
	var idle []net.Conn
	defer func() {
		for _, c := range idle {
			_ = c.Close()
		}
	}()
	for {
		select {
		case <-stop:
			return
		case <-time.After(20 * time.Millisecond):
		}
		if len(idle) < 4 {
			if c, err := net.Dial("tcp", addr); err == nil {
				idle = append(idle, c)
			}
		}
		idle = dropClosed(idle)
	}
}

func dropClosed(conns []net.Conn) []net.Conn {
	kept := conns[:0]
	for _, c := range conns {
		if !isClosed(c) {
			kept = append(kept, c)
		}
	}
	return kept
}

func TestAdmittedBudgetPerDeviceRefusesExcessConnections(t *testing.T) {
	limits := Limits{PendingTotal: 8, PendingPerSource: 8, AdmittedTotal: 8, AdmittedPerDevice: 1, HandshakeTimeout: time.Second}
	f := startFixture(t, limits)
	cert, _ := f.enroll("Laptop", domain.AccessWrite)
	first := dialTLSConn(t, f, &cert)
	defer first.Close()

	second := dialTLSConn(t, f, &cert)
	defer second.Close()

	if !closedByServer(second, time.Second) {
		t.Fatal("second connection of one device admitted past its budget")
	}
	if closedByServer(first, 200*time.Millisecond) {
		t.Fatal("first connection closed")
	}
}

func dialTLSConn(t *testing.T, f *fixture, cert *tls.Certificate) *tls.Conn {
	t.Helper()
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: requestTimeout}, "tcp", f.addr, f.tlsConfig(cert))
	if err != nil {
		t.Fatalf("dial error = %v", err)
	}
	return conn
}

package api

import (
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

type manualClock struct{ now time.Time }

func (m *manualClock) Now() time.Time { return m.now }

func TestThrottledLogWritesOneLinePerSourceAndReasonPerMinute(t *testing.T) {
	var lines []string
	clock := &manualClock{now: time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)}
	logs := newThrottledLog(func(format string, args ...any) { lines = append(lines, format) }, clock.Now)

	logs.record("203.0.113.5", "tls: bad certificate")
	logs.record("203.0.113.5", "tls: bad certificate")
	logs.record("203.0.113.5", "tls: unknown")
	clock.now = clock.now.Add(time.Minute)
	logs.record("203.0.113.5", "tls: bad certificate")

	if len(lines) != 3 {
		t.Fatalf("logged %d lines, want 3", len(lines))
	}
}

func TestTrackerClosesOnlyConnectionsOfThatDevice(t *testing.T) {
	tracker := NewTracker()
	a1, a2 := newPipe(t)
	b1, _ := newPipe(t)
	tracker.track("fp-a", a1, time.Now().Add(time.Hour))
	tracker.track("fp-a", a2, time.Now().Add(time.Hour))
	tracker.track("fp-b", b1, time.Now().Add(time.Hour))

	tracker.CloseFor("fp-a")

	if !isClosed(a1) || !isClosed(a2) {
		t.Fatal("device connections left open")
	}
	if isClosed(b1) {
		t.Fatal("another device's connection was closed")
	}
	tracker.forget(a1)
	if _, ok := tracker.byConn[a1]; ok {
		t.Fatal("forgotten connection still tracked")
	}
}

func newPipe(t *testing.T) (net.Conn, net.Conn) {
	t.Helper()
	left, right := net.Pipe()
	t.Cleanup(func() {
		_ = left.Close()
		_ = right.Close()
	})
	return left, right
}

func isClosed(conn net.Conn) bool {
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Millisecond))
	_, err := conn.Read(make([]byte, 1))
	netErr, ok := err.(net.Error)
	return err != nil && !(ok && netErr.Timeout())
}

func TestServeReturnsListenErrorWhenPortIsTaken(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	defer taken.Close()

	err = Serve(t.Context(), ServerOptions{Addr: taken.Addr().String(), Service: nil, Handler: nil, Tracker: NewTracker(), Now: time.Now})

	if err == nil {
		t.Fatal("Serve() on a taken port returned no error")
	}
}

func TestTrackerClosesConnectionAtCertificateExpiry(t *testing.T) {
	tracker := NewTracker()
	conn, _ := newPipe(t)

	tracker.track("fp-a", conn, time.Now().Add(100*time.Millisecond))

	if !waitClosed(conn, 3*time.Second) {
		t.Fatal("connection stayed open past the certificate expiry")
	}
}

func waitClosed(conn net.Conn, within time.Duration) bool {
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		if isClosed(conn) {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

func TestThrottledLogCapsLinesPerMinuteAndReportsOmitted(t *testing.T) {
	var lines []string
	clock := &manualClock{now: time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)}
	logs := newThrottledLog(func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }, clock.Now)
	for i := range 40 {
		logs.record(fmt.Sprintf("203.0.113.%d", i), "tls: bad")
	}
	clock.now = clock.now.Add(time.Minute)
	logs.record("198.51.100.1", "tls: bad")

	if len(lines) != maxLogLines+2 {
		t.Fatalf("logged %d lines, want %d", len(lines), maxLogLines+2)
	}
	if !strings.Contains(lines[len(lines)-2], "10 more lines left out") {
		t.Fatalf("omitted summary missing: %q", lines[len(lines)-2])
	}
}

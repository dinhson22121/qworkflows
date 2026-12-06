package infrastructure

import (
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
)

const (
	shortGrace      = 100 * time.Millisecond
	goroutineWindow = 2 * time.Second
	forcedCloseCap  = 5 * time.Second
	goroutinePoll   = 20 * time.Millisecond
)

func TestRespondRejectsUnknownAndAlreadyAnsweredRequests(t *testing.T) {
	proc := startFake(t, newFakeLauncher())
	nextEvent(t, proc.Events())
	events := runTurn(t, proc, "bash ls", true)
	requestID := findKind(events, application.ProcPermissionRequest).RequestID

	if err := proc.Respond("no-such-request", true, ""); !errors.Is(err, application.ErrUnknownRequest) {
		t.Fatalf("unknown request err = %v", err)
	}
	if err := proc.Respond(requestID, true, ""); !errors.Is(err, application.ErrUnknownRequest) {
		t.Fatalf("already answered err = %v", err)
	}
}

func TestSendAfterCloseReturnsSessionStopped(t *testing.T) {
	proc := startFake(t, newFakeLauncher())
	nextEvent(t, proc.Events())
	if err := proc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if err := proc.Send("late"); !errors.Is(err, application.ErrSessionStopped) {
		t.Fatalf("Send after close err = %v", err)
	}
	if err := proc.Respond("x", false, "no"); !errors.Is(err, application.ErrUnknownRequest) {
		t.Fatalf("Respond after close err = %v", err)
	}
}

func TestCloseIsIdempotentAndClosesEventsWithExit(t *testing.T) {
	proc := startFake(t, newFakeLauncher())
	nextEvent(t, proc.Events())

	if err := proc.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := proc.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	for ev := range proc.Events() {
		if ev.Kind == application.ProcExited {
			return
		}
	}
	t.Fatal("events closed without ProcExited")
}

func TestProcessExitEmitsProcExitedThenCloses(t *testing.T) {
	t.Setenv("CLAUDE_FAKECLI_SCRIPT", "exit-after-init")
	proc := startFake(t, newFakeLauncher())

	if ev := nextEvent(t, proc.Events()); ev.Kind != application.ProcInit {
		t.Fatalf("first event = %+v", ev)
	}
	if ev := nextEvent(t, proc.Events()); ev.Kind != application.ProcExited {
		t.Fatalf("second event = %+v", ev)
	}
	if _, ok := <-proc.Events(); ok {
		t.Fatal("events channel must be closed after ProcExited")
	}
}

func TestCloseEscalatesToSigtermWhenStdinClosedButProcessSleeps(t *testing.T) {
	launcher := newFakeLauncher()
	launcher.exitGrace = shortGrace
	launcher.termGrace = forcedCloseCap
	proc := startFake(t, launcher)
	nextEvent(t, proc.Events())
	if err := proc.Send("sleep"); err != nil {
		t.Fatalf("Send: %v", err)
	}

	start := time.Now()
	if err := proc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if elapsed := time.Since(start); elapsed > forcedCloseCap {
		t.Fatalf("Close took %s", elapsed)
	}
	assertExitEvent(t, proc)
}

func TestCloseForcesKillWhenSigtermIgnored(t *testing.T) {
	t.Setenv("CLAUDE_FAKECLI_IGNORE_TERM", "1")
	launcher := newFakeLauncher()
	launcher.exitGrace = shortGrace
	launcher.termGrace = shortGrace
	proc := startFake(t, launcher)
	nextEvent(t, proc.Events())
	if err := proc.Send("sleep"); err != nil {
		t.Fatalf("Send: %v", err)
	}

	start := time.Now()
	if err := proc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if elapsed := time.Since(start); elapsed > forcedCloseCap {
		t.Fatalf("forced close took %s, want under %s", elapsed, forcedCloseCap)
	}
	assertExitEvent(t, proc)
}

func TestCloseReapsProcessAndLeavesNoGoroutines(t *testing.T) {
	before := runtime.NumGoroutine()
	proc := startFake(t, newFakeLauncher())
	nextEvent(t, proc.Events())
	runTurn(t, proc, "ping", true)

	if err := proc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	for range proc.Events() {
	}

	deadline := time.Now().Add(goroutineWindow)
	for runtime.NumGoroutine() > before && time.Now().Before(deadline) {
		time.Sleep(goroutinePoll)
	}
	if after := runtime.NumGoroutine(); after > before {
		t.Fatalf("goroutines before=%d after=%d", before, after)
	}
}

func TestCloseReturnsWhileConsumerIsNotDraining(t *testing.T) {
	launcher := newFakeLauncher()
	launcher.exitGrace = shortGrace
	launcher.termGrace = shortGrace
	proc := startFake(t, launcher)
	nextEvent(t, proc.Events())
	if err := proc.Send("sleep"); err != nil {
		t.Fatalf("Send: %v", err)
	}

	done := make(chan error, 1)
	go func() { done <- proc.Close() }()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Close: %v", err)
		}
	case <-time.After(forcedCloseCap):
		t.Fatal("Close blocked while consumer was not draining events")
	}
}

func assertExitEvent(t *testing.T, proc application.Process) {
	t.Helper()
	for ev := range proc.Events() {
		if ev.Kind == application.ProcExited {
			return
		}
	}
	t.Fatal("events closed without ProcExited")
}

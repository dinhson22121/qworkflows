package infrastructure

import (
	"errors"
	"os/exec"
	"sync"
	"syscall"
	"testing"
	"time"
)

const (
	zombieSettle        = 200 * time.Millisecond
	exitAfterInitScript = "exit-after-init"
)

func TestAwaitLeaderExitKeepsExitedChildReapable(t *testing.T) {
	cmd := exec.Command("true")
	if err := cmd.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	time.Sleep(zombieSettle)

	if err := awaitLeaderExit(cmd.Process.Pid); err != nil {
		t.Fatalf("awaitLeaderExit: %v", err)
	}
	if err := syscall.Kill(cmd.Process.Pid, 0); err != nil {
		t.Fatalf("exited child must still exist unreaped: %v", err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("Wait after awaitLeaderExit: %v", err)
	}
}

func TestAwaitLeaderExitBlocksUntilRunningChildExits(t *testing.T) {
	cmd := exec.Command("sleep", "300")
	if err := cmd.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- awaitLeaderExit(cmd.Process.Pid) }()

	if err := cmd.Process.Kill(); err != nil {
		t.Fatalf("Kill: %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("awaitLeaderExit: %v", err)
		}
	case <-time.After(eventTimeout):
		t.Fatal("awaitLeaderExit did not return after child exited")
	}
	_ = cmd.Wait()
}

func TestAwaitLeaderExitFailsForAlreadyReapedChild(t *testing.T) {
	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}

	if err := awaitLeaderExit(cmd.Process.Pid); err == nil {
		t.Fatal("awaitLeaderExit on reaped child must fail")
	}
}

type recordedSignal struct {
	sig    syscall.Signal
	reaped bool
}

func TestSignalsNeverTargetGroupAfterLeaderIsReaped(t *testing.T) {
	rec := newSignalRecorder()
	launcher := newFakeLauncher()
	launcher.hooks = rec.hooks()
	launcher.exitGrace = shortGrace
	launcher.termGrace = shortGrace
	t.Setenv(scriptVar, exitAfterInitScript)
	proc := startFake(t, launcher)
	rec.attach(proc.(*cliProcess))
	nextEvent(t, proc.Events())
	waitForReap(t, proc.(*cliProcess))
	calls := rec.snapshot()

	if err := proc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := proc.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}

	if got := rec.snapshot(); len(got) != len(calls) {
		t.Fatalf("group signalled after reap: before=%d after=%d", len(calls), len(got))
	}
	assertNoSignalAfterReap(t, rec.snapshot())
}

func TestCloseSignalsGroupOnlyBeforeLeaderIsReaped(t *testing.T) {
	rec := newSignalRecorder()
	launcher := newFakeLauncher()
	launcher.hooks = rec.hooks()
	launcher.exitGrace = shortGrace
	launcher.termGrace = shortGrace
	proc := startFake(t, launcher)
	rec.attach(proc.(*cliProcess))
	nextEvent(t, proc.Events())
	if err := proc.Send("sleep"); err != nil {
		t.Fatalf("Send: %v", err)
	}

	if err := proc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	calls := rec.snapshot()
	if len(calls) == 0 || calls[len(calls)-1].sig != syscall.SIGKILL {
		t.Fatalf("Close must end with SIGKILL sweep, got %+v", calls)
	}
	assertNoSignalAfterReap(t, calls)
}

func TestFallbackWithoutNonReapingWaitStillStopsProcess(t *testing.T) {
	launcher := newFakeLauncher()
	launcher.hooks = &sysHooks{
		awaitExit: func(int) error { return errors.New("unsupported") },
		killGroup: signalProcessGroup,
	}
	launcher.exitGrace = shortGrace
	launcher.termGrace = shortGrace
	proc := startFake(t, launcher)
	nextEvent(t, proc.Events())
	if err := proc.Send("sleep"); err != nil {
		t.Fatalf("Send: %v", err)
	}

	if err := proc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	assertExitEvent(t, proc)
}

type signalRecorder struct {
	mu    sync.Mutex
	proc  *cliProcess
	calls []recordedSignal
}

func newSignalRecorder() *signalRecorder {
	return &signalRecorder{}
}

func (r *signalRecorder) attach(p *cliProcess) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.proc = p
}

func (r *signalRecorder) hooks() *sysHooks {
	base := defaultSysHooks
	base.killGroup = r.kill
	return &base
}

func (r *signalRecorder) kill(pgid int, sig syscall.Signal) error {
	r.mu.Lock()
	r.calls = append(r.calls, recordedSignal{sig: sig, reaped: r.reapedLocked()})
	r.mu.Unlock()
	return signalProcessGroup(pgid, sig)
}

func (r *signalRecorder) reapedLocked() bool {
	return r.proc != nil && isClosed(r.proc.exited)
}

func (r *signalRecorder) snapshot() []recordedSignal {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]recordedSignal(nil), r.calls...)
}

func isClosed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

func assertNoSignalAfterReap(t *testing.T, calls []recordedSignal) {
	t.Helper()
	for _, c := range calls {
		if c.reaped {
			t.Fatalf("signal %v delivered after leader was reaped", c.sig)
		}
	}
}

func waitForReap(t *testing.T, proc *cliProcess) {
	t.Helper()
	select {
	case <-proc.exited:
	case <-time.After(eventTimeout):
		t.Fatal("leader was not reaped in time")
	}
}

package infrastructure

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
)

const (
	spawnChildScript = "spawn-child"
	spawnExitScript  = "spawn-exit"
	scriptVar        = "CLAUDE_FAKECLI_SCRIPT"
	pidFileVar       = "CLAUDE_FAKECLI_PIDFILE"
)

func TestCloseKillsBackgroundChildInProcessGroup(t *testing.T) {
	proc, childPID := startWithBackgroundChild(t, spawnChildScript)

	if err := proc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	assertProcessGone(t, childPID)
}

func TestBackgroundChildKilledWhenLeaderExitsOnItsOwn(t *testing.T) {
	proc, childPID := startWithBackgroundChild(t, spawnExitScript)

	waitForProcExited(t, proc.Events())

	assertProcessGone(t, childPID)
}

func startWithBackgroundChild(t *testing.T, script string) (application.Process, int) {
	t.Helper()
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	t.Setenv(scriptVar, script)
	t.Setenv(pidFileVar, pidFile)
	proc := startFake(t, newFakeLauncher())
	if ev := nextEvent(t, proc.Events()); ev.Kind != application.ProcInit {
		t.Fatalf("first event = %+v", ev)
	}
	return proc, readChildPID(t, pidFile)
}

func readChildPID(t *testing.T, path string) int {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read child pid file: %v", err)
	}
	pid, err := strconv.Atoi(string(raw))
	if err != nil {
		t.Fatalf("parse child pid %q: %v", raw, err)
	}
	return pid
}

func waitForProcExited(t *testing.T, events <-chan application.ProcessEvent) {
	t.Helper()
	timeout := time.After(eventTimeout)
	for {
		select {
		case ev, ok := <-events:
			if !ok {
				t.Fatal("events closed without ProcExited")
			}
			if ev.Kind == application.ProcExited {
				return
			}
		case <-timeout:
			t.Fatal("timed out waiting for ProcExited")
		}
	}
}

func assertProcessGone(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(eventTimeout)
	for {
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			return
		}
		if !time.Now().Before(deadline) {
			t.Fatalf("background child pid %d still alive", pid)
		}
		time.Sleep(goroutinePoll)
	}
}

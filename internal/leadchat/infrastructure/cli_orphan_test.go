//go:build !windows

package infrastructure

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
)

const (
	spawnChildScript      = "spawn-child"
	spawnExitScript       = "spawn-exit"
	spawnTrapTermScript   = "spawn-trap-term"
	spawnIgnoreTermScript = "spawn-ignore-term"
	scriptVar             = "CLAUDE_FAKECLI_SCRIPT"
	pidFileVar            = "CLAUDE_FAKECLI_PIDFILE"
	markerVar             = "CLAUDE_FAKECLI_MARKER"
	cleanExitMarker       = "clean\n"
	groupChildGrace       = 500 * time.Millisecond
)

func TestCloseKillsBackgroundChildInProcessGroup(t *testing.T) {
	proc, childPID := startWithBackgroundChild(t, newFakeLauncher(), spawnChildScript)

	if err := proc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	assertProcessGone(t, childPID)
}

func TestBackgroundChildKilledWhenLeaderExitsOnItsOwn(t *testing.T) {
	proc, childPID := startWithBackgroundChild(t, newFakeLauncher(), spawnExitScript)

	waitForProcExited(t, proc.Events())

	assertProcessGone(t, childPID)
}

func startWithBackgroundChild(t *testing.T, launcher *CLILauncher, script string) (application.Process, int) {
	t.Helper()
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	t.Setenv(scriptVar, script)
	t.Setenv(pidFileVar, pidFile)
	proc := startFake(t, launcher)
	if ev := nextEvent(t, proc.Events()); ev.Kind != application.ProcReady {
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
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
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

func TestGroupChildGetsTermGraceToExitCleanly(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "clean.marker")
	t.Setenv(markerVar, marker)
	launcher := newFakeLauncher()
	launcher.termGrace = groupChildGrace
	proc, _ := startWithBackgroundChild(t, launcher, spawnTrapTermScript)

	waitForProcExited(t, proc.Events())

	raw, err := os.ReadFile(marker)
	if err != nil {
		t.Fatalf("child was SIGKILLed before its SIGTERM handler finished: %v", err)
	}
	if string(raw) != cleanExitMarker {
		t.Fatalf("marker = %q, want %q", raw, cleanExitMarker)
	}
}

func TestGroupChildIgnoringTermIsKilledOnlyAfterGrace(t *testing.T) {
	launcher := newFakeLauncher()
	launcher.termGrace = groupChildGrace
	start := time.Now()
	proc, childPID := startWithBackgroundChild(t, launcher, spawnIgnoreTermScript)

	waitForProcExited(t, proc.Events())

	if elapsed := time.Since(start); elapsed < groupChildGrace {
		t.Fatalf("SIGKILL sweep came after %s, want at least the %s term grace", elapsed, groupChildGrace)
	}
	assertProcessGone(t, childPID)
}

package infrastructure

import (
	"errors"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

const aliveProbeWindow = 200 * time.Millisecond

func TestRegistrationErrorTreatsESRCHAsExited(t *testing.T) {
	if err := registrationError(syscall.ESRCH); err != nil {
		t.Fatalf("ESRCH must be reported as exited, got %v", err)
	}
}

func TestRegistrationErrorPropagatesOtherErrors(t *testing.T) {
	for _, errno := range []syscall.Errno{syscall.EPERM, syscall.EINVAL, syscall.EBADF} {
		if err := registrationError(errno); !errors.Is(err, errno) {
			t.Fatalf("registrationError(%v) = %v, want the error back", errno, err)
		}
	}
}

func TestAwaitLeaderExitReturnsForChildThatExitedBeforeWait(t *testing.T) {
	cmd := exec.Command("true")
	if err := cmd.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	time.Sleep(zombieSettle)

	done := make(chan error, 1)
	go func() { done <- awaitLeaderExit(cmd.Process.Pid) }()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("awaitLeaderExit for exited child: %v", err)
		}
	case <-time.After(eventTimeout):
		t.Fatal("awaitLeaderExit blocked for an already exited child")
	}
	_ = cmd.Wait()
}

func TestAwaitLeaderExitDoesNotReportExitWhileChildAlive(t *testing.T) {
	cmd := exec.Command("sleep", "300")
	if err := cmd.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	done := make(chan error, 1)
	go func() { done <- awaitLeaderExit(cmd.Process.Pid) }()

	select {
	case err := <-done:
		t.Fatalf("awaitLeaderExit returned %v while child is alive", err)
	case <-time.After(aliveProbeWindow):
	}
	if err := syscall.Kill(cmd.Process.Pid, 0); err != nil {
		t.Fatalf("child must still be alive: %v", err)
	}
}

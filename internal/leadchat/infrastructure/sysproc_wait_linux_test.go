package infrastructure

import (
	"os/exec"
	"testing"
)

func TestAwaitLeaderExitFailsForAlreadyReapedChild(t *testing.T) {
	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}

	if err := awaitLeaderExit(cmd.Process.Pid); err == nil {
		t.Fatal("awaitLeaderExit on reaped child must fail")
	}
}

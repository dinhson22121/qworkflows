package infrastructure

import (
	"context"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
)

func TestKillLeakedFakeCLIReportsAndKillsLiveTrackedChild(t *testing.T) {
	launcher := newFakeLauncher()
	proc, err := launcher.Start(context.Background(), application.StartSpec{Dir: t.TempDir(), Model: "sonnet"})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = proc.Close() })
	trackFakeCLI(t, proc)
	pid := proc.(*cliProcess).cmd.Process.Pid
	nextEvent(t, proc.Events())

	leaked := killLeakedFakeCLI()

	if len(leaked) != 1 {
		t.Fatalf("leaked = %v, want exactly the tracked live child", leaked)
	}
	awaitDead(t, pid)
	fakeCLIMu.Lock()
	delete(fakeCLIPIDs, pid)
	fakeCLIMu.Unlock()
}

func awaitDead(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(eventTimeout)
	for isAlive(pid) {
		if time.Now().After(deadline) {
			t.Fatalf("leaked pid %d must be killed by the guard", pid)
		}
		time.Sleep(goroutinePoll)
	}
}

func TestIsAliveFalseForReapedProcess(t *testing.T) {
	proc, err := newFakeLauncher().Start(context.Background(), application.StartSpec{Dir: t.TempDir(), Model: "sonnet"})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	pid := proc.(*cliProcess).cmd.Process.Pid
	if err := proc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if isAlive(pid) {
		t.Fatalf("pid %d still reported alive after Close", pid)
	}
}

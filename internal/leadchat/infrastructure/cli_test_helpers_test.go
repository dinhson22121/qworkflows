package infrastructure

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
)

const eventTimeout = 10 * time.Second

var fakeCLIPath string

func TestMain(m *testing.M) {
	os.Exit(runWithFakeCLI(m))
}

func runWithFakeCLI(m *testing.M) int {
	dir, err := os.MkdirTemp("", "leadchat-fakecli-")
	if err != nil {
		return failSetup(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	bin := filepath.Join(dir, "fakecli")
	out, err := exec.Command("go", "build", "-o", bin, "./testdata/fakecli").CombinedOutput()
	if err != nil {
		os.Stderr.Write(out)
		return failSetup(err)
	}
	fakeCLIPath = bin
	return m.Run()
}

func failSetup(err error) int {
	os.Stderr.WriteString("setup failed: " + err.Error() + "\n")
	return 1
}

func newFakeLauncher() *CLILauncher {
	return &CLILauncher{Bin: fakeCLIPath}
}

func startFake(t *testing.T, launcher *CLILauncher) application.Process {
	t.Helper()
	proc, err := launcher.Start(context.Background(), application.StartSpec{Dir: t.TempDir(), Model: "sonnet"})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = proc.Close() })
	return proc
}

func nextEvent(t *testing.T, events <-chan application.ProcessEvent) application.ProcessEvent {
	t.Helper()
	select {
	case ev, ok := <-events:
		if !ok {
			t.Fatal("events channel closed unexpectedly")
		}
		return ev
	case <-time.After(eventTimeout):
		t.Fatal("timed out waiting for process event")
	}
	return application.ProcessEvent{}
}

func runTurn(t *testing.T, proc application.Process, text string, allow bool) []application.ProcessEvent {
	t.Helper()
	if err := proc.Send(text); err != nil {
		t.Fatalf("Send: %v", err)
	}
	var out []application.ProcessEvent
	for {
		ev := nextEvent(t, proc.Events())
		out = append(out, ev)
		switch ev.Kind {
		case application.ProcPermissionRequest:
			if err := proc.Respond(ev.RequestID, allow, policyDenyMessage); err != nil {
				t.Fatalf("Respond: %v", err)
			}
		case application.ProcResult:
			return out
		}
	}
}

const policyDenyMessage = "policy says no"

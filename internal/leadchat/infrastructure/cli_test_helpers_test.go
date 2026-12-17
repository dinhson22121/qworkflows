package infrastructure

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
)

const (
	eventTimeout = 10 * time.Second
	fakeValueLen = 40
)

func fakeValue() string {
	return strings.Repeat("0", fakeValueLen)
}

var fakeCLIPath string

var (
	fakeCLIMu   sync.Mutex
	fakeCLIPIDs = map[int]string{}
)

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
	code := m.Run()
	if leaked := killLeakedFakeCLI(); len(leaked) > 0 {
		os.Stderr.WriteString("fakecli processes outlived their tests: " + strings.Join(leaked, "; ") + "\n")
		if code == 0 {
			code = 1
		}
	}
	return code
}

func killLeakedFakeCLI() []string {
	fakeCLIMu.Lock()
	defer fakeCLIMu.Unlock()
	var leaked []string
	for pid, owner := range fakeCLIPIDs {
		if !isAlive(pid) {
			continue
		}
		leaked = append(leaked, fmt.Sprintf("pid %d started by %s", pid, owner))
		_ = signalProcessGroup(pid, syscall.SIGKILL)
	}
	return leaked
}

func isAlive(pid int) bool {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	defer func() { _ = proc.Release() }()
	return proc.Signal(syscall.Signal(0)) == nil
}

func trackFakeCLI(t *testing.T, proc application.Process) {
	t.Helper()
	pid := proc.(*cliProcess).cmd.Process.Pid
	fakeCLIMu.Lock()
	defer fakeCLIMu.Unlock()
	fakeCLIPIDs[pid] = t.Name()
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
	trackFakeCLI(t, proc)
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
			if err := proc.Respond(ev.RequestID, allow, policyDenyMessage, ev.Input); err != nil {
				t.Fatalf("Respond: %v", err)
			}
		case application.ProcResult:
			return out
		}
	}
}

const policyDenyMessage = "policy says no"

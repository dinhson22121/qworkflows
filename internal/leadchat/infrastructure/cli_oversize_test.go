//go:build !windows

package infrastructure

import (
	"testing"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
)

const hugeLineScriptName = "huge-line"

func TestOversizedStdoutLineTerminatesLeadAndEmitsExit(t *testing.T) {
	t.Setenv(scriptVar, hugeLineScriptName)
	proc := startFake(t, newFakeLauncher())
	pid := proc.(*cliProcess).cmd.Process.Pid

	kinds := collectKindsUntilExited(t, proc.Events())

	n := len(kinds)
	if n < 2 || kinds[n-2] != application.ProcError || kinds[n-1] != application.ProcExited {
		t.Fatalf("kinds = %v, want error immediately followed by exited", kinds)
	}
	if err := proc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	assertProcessGone(t, pid)
}

func collectKindsUntilExited(t *testing.T, events <-chan application.ProcessEvent) []application.ProcessEventKind {
	t.Helper()
	var kinds []application.ProcessEventKind
	for {
		ev := nextEvent(t, events)
		kinds = append(kinds, ev.Kind)
		if ev.Kind == application.ProcExited {
			return kinds
		}
	}
}

//go:build !windows

package infrastructure

import "testing"

const hugeLineScriptName = "huge-line"

func TestOversizedStdoutLineTerminatesLeadAndEmitsExit(t *testing.T) {
	t.Setenv(scriptVar, hugeLineScriptName)
	proc := startFake(t, newFakeLauncher())
	pid := proc.(*cliProcess).cmd.Process.Pid

	waitForProcExited(t, proc.Events())

	if err := proc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	assertProcessGone(t, pid)
}

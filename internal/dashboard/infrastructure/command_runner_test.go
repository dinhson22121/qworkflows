package infrastructure

import (
	"context"
	"os/exec"
	"strings"
	"testing"
)

func requireBinary(t *testing.T, name string) {
	t.Helper()
	if _, err := exec.LookPath(name); err != nil {
		t.Skipf("%s not installed: %v", name, err)
	}
}

func TestExecRunnerRunsCommandInDirectory(t *testing.T) {
	requireBinary(t, "git")
	dir := t.TempDir()
	initRepo(t, dir)

	out, err := ExecRunner{}.Run(context.Background(), dir, "git", "rev-parse", "--is-inside-work-tree")

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if strings.TrimSpace(string(out)) != "true" {
		t.Errorf("output = %q, want true", out)
	}
}

func TestExecRunnerReturnsErrorForMissingBinary(t *testing.T) {
	_, err := ExecRunner{}.Run(context.Background(), t.TempDir(), "definitely-not-a-real-binary-qwf")

	if err == nil {
		t.Fatal("Run() error = nil, want missing binary error")
	}
}

func TestExecRunnerCapsStdoutAtOneMebibyte(t *testing.T) {
	requireBinary(t, "head")

	out, err := ExecRunner{}.Run(context.Background(), t.TempDir(), "head", "-c", "2097152", "/dev/zero")

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(out) != maxOutputBytes {
		t.Errorf("len(output) = %d, want %d", len(out), maxOutputBytes)
	}
}

func TestExecRunnerExportsNonInteractiveEnvironment(t *testing.T) {
	requireBinary(t, "env")

	out, err := ExecRunner{}.Run(context.Background(), t.TempDir(), "env")

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	for _, want := range nonInteractiveEnv {
		if !strings.Contains(string(out), want) {
			t.Errorf("environment missing %q", want)
		}
	}
}

package infrastructure

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestRunnerReturnsOutput(t *testing.T) {
	requireBinary(t, "printf")
	out, err := Runner{}.Run(context.Background(), "printf", nil, "hello")
	if err != nil || string(out) != "hello" {
		t.Fatalf("out = %q, err = %v", out, err)
	}
}

func TestRunnerReportsMissingCommand(t *testing.T) {
	_, err := Runner{}.Run(context.Background(), "qw-no-such-binary-for-tests", nil)
	if !errors.Is(err, errMissingCommand) {
		t.Fatalf("err = %v", err)
	}
}

func TestRunnerStopsCommandsAtTheTimeout(t *testing.T) {
	requireBinary(t, "sleep")
	start := time.Now()
	_, err := Runner{Timeout: 50 * time.Millisecond}.Run(context.Background(), "sleep", nil, "5")
	if err == nil || time.Since(start) > 3*time.Second {
		t.Fatalf("err = %v after %v", err, time.Since(start))
	}
}

func TestRunnerRefusesOversizedOutput(t *testing.T) {
	requireBinary(t, "head")
	_, err := Runner{MaxOutput: 100}.Run(context.Background(), "head", nil, "-c", "5000", "/dev/zero")
	if !errors.Is(err, errOutputTooLarge) {
		t.Fatalf("err = %v", err)
	}
}

func TestRunnerPassesStdin(t *testing.T) {
	requireBinary(t, "cat")
	out, err := Runner{}.Run(context.Background(), "cat", strings.NewReader("piped"))
	if err != nil || string(out) != "piped" {
		t.Fatalf("out = %q, err = %v", out, err)
	}
}

func TestRunnerDefaultsAreTwoSecondsAndOneMiB(t *testing.T) {
	var r Runner
	if r.timeout() != 2*time.Second || r.maxOutput() != 1<<20 {
		t.Fatalf("defaults = %v, %d", r.timeout(), r.maxOutput())
	}
}

func TestExitErrorsAreKeptForCallers(t *testing.T) {
	requireBinary(t, "false")
	_, err := Runner{}.Run(context.Background(), "false", nil)
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("err = %v, want exit error", err)
	}
}

func requireBinary(t *testing.T, name string) {
	t.Helper()
	if _, err := exec.LookPath(name); err != nil {
		t.Skipf("%s not installed", name)
	}
}

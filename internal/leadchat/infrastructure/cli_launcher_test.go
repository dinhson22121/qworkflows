package infrastructure

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
)

const fakeSessionID = "00000000-0000-4000-8000-000000000001"

func TestEchoFlowStreamsTextAndResult(t *testing.T) {
	proc := startFake(t, newFakeLauncher())
	if ready := nextEvent(t, proc.Events()); ready.Kind != application.ProcReady {
		t.Fatalf("the lead must be ready before it gets a message, got %+v", ready)
	}

	events := runTurn(t, proc, "hello alice", true)
	if init := events[0]; init.Kind != application.ProcInit || init.SessionID != fakeSessionID {
		t.Fatalf("init = %+v", init)
	}

	var deltas strings.Builder
	var assistant string
	for _, ev := range events {
		switch ev.Kind {
		case application.ProcTextDelta:
			deltas.WriteString(ev.Text)
		case application.ProcAssistantText:
			assistant = ev.Text
		}
	}
	if deltas.String() != "echo: hello alice" || assistant != "echo: hello alice" {
		t.Fatalf("deltas=%q assistant=%q", deltas.String(), assistant)
	}
	if last := events[len(events)-1]; last.Kind != application.ProcResult || last.IsError {
		t.Fatalf("last event = %+v", last)
	}
}

func TestWriteAllowCreatesFile(t *testing.T) {
	proc := startFake(t, newFakeLauncher())
	nextEvent(t, proc.Events())
	target := filepath.Join(t.TempDir(), "alice.txt")

	events := runTurn(t, proc, "write "+target, true)

	raw, err := os.ReadFile(target)
	if err != nil || string(raw) != "hi" {
		t.Fatalf("file content = %q err=%v", raw, err)
	}
	assertToolFlow(t, events, "Write", false)
}

func TestWriteDenyLeavesFileAbsent(t *testing.T) {
	proc := startFake(t, newFakeLauncher())
	nextEvent(t, proc.Events())
	target := filepath.Join(t.TempDir(), "bob.txt")

	events := runTurn(t, proc, "write "+target, false)

	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("file must not exist after deny, stat err=%v", err)
	}
	assertToolFlow(t, events, "Write", true)
	if result := findKind(events, application.ProcToolResult); result.Text != policyDenyMessage {
		t.Fatalf("deny message = %q", result.Text)
	}
}

func TestBashAllowDoesNotExecuteAndReportsResult(t *testing.T) {
	proc := startFake(t, newFakeLauncher())
	nextEvent(t, proc.Events())

	events := runTurn(t, proc, "bash rm -rf /tmp/never", true)

	assertToolFlow(t, events, "Bash", false)
	if result := findKind(events, application.ProcToolResult); result.Text != "not executed (fake)" {
		t.Fatalf("tool result = %q", result.Text)
	}
}

func TestNoisyStdoutIsTolerated(t *testing.T) {
	t.Setenv("CLAUDE_FAKECLI_SCRIPT", "noisy")
	proc := startFake(t, newFakeLauncher())
	nextEvent(t, proc.Events())

	events := runTurn(t, proc, "still works", true)

	if findKind(events, application.ProcAssistantText).Text != "echo: still works" {
		t.Fatalf("noisy stream broke the reply: %v", kindsOf(events))
	}
}

func TestAllowlistHidesNonAllowedVariablesFromChild(t *testing.T) {
	t.Setenv("QW_SECRET", fakeValue())
	t.Setenv("GOOGLE_CLIENT_SECRET", fakeValue())
	t.Setenv("AWS_ACCESS_KEY_ID", fakeValue())
	t.Setenv("GITHUB_TOKEN", fakeValue())
	t.Setenv("ANTHROPIC_API_KEY", fakeValue())
	proc := startFake(t, newFakeLauncher())
	nextEvent(t, proc.Events())

	events := runTurn(t, proc, "env", true)

	want := "QW_SECRET=absent QW_DB_TOKEN=absent GOOGLE_CLIENT_SECRET=absent AWS_ACCESS_KEY_ID=absent GITHUB_TOKEN=absent ANTHROPIC_API_KEY=present"
	if got := findKind(events, application.ProcAssistantText).Text; got != want {
		t.Fatalf("child env report = %q, want %q", got, want)
	}
}

func TestStartFiltersInjectedEnvironmentThroughAllowlist(t *testing.T) {
	launcher := &CLILauncher{
		Bin: fakeCLIPath,
		Env: func() []string {
			return []string{"PATH=" + os.Getenv("PATH"), "QW_DB_TOKEN=" + fakeValue(), "ANTHROPIC_API_KEY=" + fakeValue(), "RANDOM=r"}
		},
	}
	proc := startFake(t, launcher)
	nextEvent(t, proc.Events())

	events := runTurn(t, proc, "env", true)

	want := "QW_SECRET=absent QW_DB_TOKEN=absent GOOGLE_CLIENT_SECRET=absent AWS_ACCESS_KEY_ID=absent GITHUB_TOKEN=absent ANTHROPIC_API_KEY=present"
	if got := findKind(events, application.ProcAssistantText).Text; got != want {
		t.Fatalf("injected env report = %q, want %q", got, want)
	}
}

func TestStartRejectsInvalidSpecs(t *testing.T) {
	validDir := t.TempDir()
	filePath := filepath.Join(validDir, "file.txt")
	if err := os.WriteFile(filePath, []byte("x"), 0o600); err != nil {
		t.Fatalf("seed file: %v", err)
	}
	tests := []struct {
		name    string
		dir     string
		model   string
		wantErr error
	}{
		{"relative dir", "relative/dir", "sonnet", errInvalidWorkDir},
		{"missing dir", filepath.Join(validDir, "missing"), "sonnet", errInvalidWorkDir},
		{"dir is a file", filePath, "sonnet", errInvalidWorkDir},
		{"empty dir", "", "sonnet", errInvalidWorkDir},
		{"empty model", validDir, "", application.ErrInvalidModel},
		{"model starting with dash", validDir, "-p", application.ErrInvalidModel},
		{"model with space", validDir, "opus x", application.ErrInvalidModel},
		{"model with shell metachar", validDir, "opus;rm", application.ErrInvalidModel},
		{"model too long", validDir, strings.Repeat("a", 65), application.ErrInvalidModel},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := newFakeLauncher().Start(context.Background(), application.StartSpec{Dir: tt.dir, Model: tt.model})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestStartRejectsMissingBinaryAndCancelledContext(t *testing.T) {
	spec := application.StartSpec{Dir: t.TempDir(), Model: "haiku"}

	if _, err := (&CLILauncher{}).Start(context.Background(), spec); !errors.Is(err, errMissingBinary) {
		t.Fatalf("missing binary err = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := newFakeLauncher().Start(ctx, spec); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled ctx err = %v", err)
	}
}

func TestStartReportsSpawnFailure(t *testing.T) {
	launcher := &CLILauncher{Bin: filepath.Join(t.TempDir(), "no-such-claude")}

	if _, err := launcher.Start(context.Background(), application.StartSpec{Dir: t.TempDir(), Model: "opus"}); err == nil {
		t.Fatal("expected spawn error for missing binary")
	}
}

func TestBuildArgsPlacesModelBetweenFixedFlags(t *testing.T) {
	args := buildArgs("opus")

	idx := -1
	for i, arg := range args {
		if arg == flagModel {
			idx = i
		}
	}
	if idx < 0 || args[idx+1] != "opus" {
		t.Fatalf("model flag not found in %v", args)
	}
	if args[0] != "-p" || args[len(args)-1] != "--strict-mcp-config" {
		t.Fatalf("unexpected argument frame: %v", args)
	}
}

func TestBuildArgsForHaikuIsExactCommandFrame(t *testing.T) {
	want := []string{
		"-p",
		"--input-format", "stream-json",
		"--output-format", "stream-json",
		"--verbose",
		"--include-partial-messages",
		"--model", "haiku",
		"--permission-mode", "manual",
		"--permission-prompt-tool", "stdio",
		"--setting-sources", "",
		"--strict-mcp-config",
	}

	if got := buildArgs("haiku"); !reflect.DeepEqual(got, want) {
		t.Fatalf("buildArgs(haiku) = %q, want %q", got, want)
	}
}

func TestCheckPlatformRejectsWindowsOnly(t *testing.T) {
	if err := checkPlatform("windows"); !errors.Is(err, application.ErrUnsupportedPlatform) {
		t.Fatalf("windows err = %v, want ErrUnsupportedPlatform", err)
	}
	if err := checkPlatform("linux"); err != nil {
		t.Fatalf("linux err = %v, want nil", err)
	}
}

func assertToolFlow(t *testing.T, events []application.ProcessEvent, tool string, denied bool) {
	t.Helper()
	use := findKind(events, application.ProcToolUse)
	if use.ToolName != tool || use.ToolUseID == "" {
		t.Fatalf("tool use = %+v", use)
	}
	req := findKind(events, application.ProcPermissionRequest)
	if req.RequestID == "" || req.ToolName != tool || req.ToolUseID != use.ToolUseID {
		t.Fatalf("permission request = %+v", req)
	}
	result := findKind(events, application.ProcToolResult)
	if result.ToolUseID != use.ToolUseID || result.IsError != denied {
		t.Fatalf("tool result = %+v (denied=%v)", result, denied)
	}
}

func findKind(events []application.ProcessEvent, kind application.ProcessEventKind) application.ProcessEvent {
	for _, ev := range events {
		if ev.Kind == kind {
			return ev
		}
	}
	return application.ProcessEvent{}
}

func TestLauncherArgsKeepManualPermissionModeVerifiedAgainstRealCLI(t *testing.T) {
	joined := strings.Join(argsAfterModel, " ")

	for _, want := range []string{"--permission-mode manual", "--permission-prompt-tool stdio", "--strict-mcp-config"} {
		if !strings.Contains(joined, want) {
			t.Errorf("launcher args %q missing %q", joined, want)
		}
	}
}

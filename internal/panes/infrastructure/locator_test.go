package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/panes/application"
	"github.com/dinhson22121/qworkflows/internal/panes/domain"
)

const (
	claudeSessionID = "s-claude-1"
	agySessionID    = "s-agy-1"
)

func TestLocatorFindsClaudeSessionInItsPane(t *testing.T) {
	tm := startTestTmux(t, "exec cat -v")
	pane := testPane(t, tm, "cat")
	claudeDir := t.TempDir()
	writeSessionFile(t, claudeDir, pane.PanePID, claudeSessionID)

	got, err := Locator{Tmux: tm, ClaudeDir: claudeDir}.Find(context.Background(), claudeSessionID)
	if err != nil {
		t.Fatal(err)
	}
	want := domain.Target{PaneID: pane.PaneID, Name: testSession, PanePID: pane.PanePID, SessionPID: pane.PanePID, Command: "cat", Tool: domain.ToolClaudeCode}
	if got != want {
		t.Fatalf("target = %+v, want %+v", got, want)
	}
}

func TestLocatorFindsAgyHoldingItsLockInItsPane(t *testing.T) {
	agyBin := buildAgyStandIn(t)
	agyDir := t.TempDir()
	lock := filepath.Join(agyDir, agyPresenceDir, agySessionID+agyLockSuffix)
	if err := os.MkdirAll(filepath.Dir(lock), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	tm := startTestTmux(t, fmt.Sprintf("exec 9<%s; exec %s 60", lock, agyBin))
	pane := testPane(t, tm, "agy")

	got, err := Locator{Tmux: tm, AgyDir: agyDir}.Find(context.Background(), agySessionID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Tool != domain.ToolAgy || got.PaneID != pane.PaneID || got.SessionPID != pane.PanePID {
		t.Fatalf("target = %+v", got)
	}
}

func TestLocatorRefusesUnknownOrInvalidSessions(t *testing.T) {
	tm := startTestTmux(t, "exec cat -v")
	testPane(t, tm, "cat")
	locator := Locator{Tmux: tm, ClaudeDir: t.TempDir(), AgyDir: t.TempDir()}
	for _, id := range []string{"", "../etc", "has space", "s-unknown"} {
		if _, err := locator.Find(context.Background(), id); !errors.Is(err, application.ErrNotFound) {
			t.Errorf("Find(%q) err = %v, want ErrNotFound", id, err)
		}
	}
}

func TestLocatorSessionOutsideAnyPaneIsNotFound(t *testing.T) {
	tm := startTestTmux(t, "exec cat -v")
	testPane(t, tm, "cat")
	claudeDir := t.TempDir()
	writeSessionFile(t, claudeDir, 999999, claudeSessionID)
	if _, err := (Locator{Tmux: tm, ClaudeDir: claudeDir}).Find(context.Background(), claudeSessionID); !errors.Is(err, application.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestLocatorWithoutTmuxServerIsNotFound(t *testing.T) {
	requireBinary(t, "tmux")
	claudeDir := t.TempDir()
	writeSessionFile(t, claudeDir, os.Getpid(), claudeSessionID)
	_, err := Locator{Tmux: Tmux{Socket: "qwtest-no-server-here"}, ClaudeDir: claudeDir}.Find(context.Background(), claudeSessionID)
	if !errors.Is(err, application.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func writeSessionFile(t *testing.T, claudeDir string, pid int, sessionID string) {
	t.Helper()
	dir := filepath.Join(claudeDir, "sessions")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"pid": %d, "sessionId": %q}`, pid, sessionID)
	if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.json", pid)), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func buildAgyStandIn(t *testing.T) string {
	t.Helper()
	requireBinary(t, "go")
	bin := filepath.Join(t.TempDir(), "agy")
	if out, err := exec.Command("go", "build", "-o", bin, "./testdata/agy").CombinedOutput(); err != nil {
		t.Fatalf("build agy stand-in: %v %s", err, out)
	}
	return bin
}

func TestAgyHolderIsFoundEvenWhenLsofExitsWithAnError(t *testing.T) {
	bin := t.TempDir()
	script := "#!/bin/sh\necho p42\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, lsofBin), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/bin:/usr/bin")
	procs := map[int]process{42: {pid: 42, comm: agyCommand}, 43: {pid: 43, comm: agyCommand}}

	pid, err := Locator{AgyDir: t.TempDir(), Runner: Runner{Timeout: time.Minute}}.agyHolder(context.Background(), "s1", procs)
	if err != nil || pid != 42 {
		t.Fatalf("pid = %d, err = %v", pid, err)
	}
}

func TestTimedOutCommandIsUnavailableNotGone(t *testing.T) {
	_, err := Runner{Timeout: 50 * time.Millisecond}.Run(context.Background(), "sleep", nil, "5")
	if got := notFoundOrUnavailable(err); got != application.ErrUnavailable {
		t.Fatalf("timeout mapped to %v", got)
	}
}

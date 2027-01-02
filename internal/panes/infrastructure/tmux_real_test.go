package infrastructure

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/panes/application"
	"github.com/dinhson22121/qworkflows/internal/panes/domain"
)

const (
	testSession      = "qwtest"
	pollInterval     = 20 * time.Millisecond
	bracketedOn      = `stty -echo; printf '\033[?2004h'; exec cat -v`
	pasteStartMarker = "^[[200~"
	pasteEndMarker   = "^[[201~"
)

func startTestTmux(t *testing.T, command string) Tmux {
	t.Helper()
	requireBinary(t, "tmux")
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		t.Fatal(err)
	}
	socket := "qwtest-" + hex.EncodeToString(buf)
	run := exec.Command("tmux", "-L", socket, "-f", "/dev/null", "new-session", "-d", "-s", testSession, "-x", "120", "-y", "30", command)
	if out, err := run.CombinedOutput(); err != nil {
		t.Fatalf("start tmux: %v %s", err, out)
	}
	t.Cleanup(func() {
		_ = exec.Command("tmux", "-L", socket, "kill-server").Run()
	})
	return Tmux{Socket: socket}
}

func testPane(t *testing.T, tm Tmux, command string) domain.Target {
	t.Helper()
	for range 100 {
		out, err := tm.run(context.Background(), nil, "list-panes", "-a", formatFlag, listPanesFmt)
		if err != nil {
			t.Fatal(err)
		}
		panes := parsePanes(out)
		if len(panes) == 1 && panes[0].command == command {
			p := panes[0]
			return domain.Target{PaneID: p.id, Name: p.name, PanePID: p.pid, SessionPID: p.pid, Command: p.command, Tool: domain.ToolClaudeCode}
		}
		time.Sleep(pollInterval)
	}
	t.Fatalf("pane never ran %q", command)
	return domain.Target{}
}

func capturePane(t *testing.T, tm Tmux, target domain.Target) string {
	t.Helper()
	out, err := tm.run(context.Background(), nil, "capture-pane", printFlag, "-J", targetFlag, target.PaneID)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func waitForText(t *testing.T, tm Tmux, target domain.Target, want string) string {
	t.Helper()
	var screen string
	for range 50 {
		screen = capturePane(t, tm, target)
		if strings.Contains(screen, want) {
			return screen
		}
		time.Sleep(pollInterval)
	}
	t.Fatalf("pane never showed %q:\n%s", want, screen)
	return ""
}

func TestScreenCapturesTextAndWidth(t *testing.T) {
	tm := startTestTmux(t, `printf 'hello pane\n'; exec cat`)
	target := testPane(t, tm, "cat")
	screen := Screen{Tmux: tm}
	waitForText(t, tm, target, "hello pane")

	capture, err := screen.Capture(context.Background(), target)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(capture.Text, "hello pane") || capture.Columns != 120 {
		t.Fatalf("capture = %+v", capture)
	}
}

func TestScreenRejectsInvalidPaneID(t *testing.T) {
	tm := startTestTmux(t, "exec cat")
	_, err := Screen{Tmux: tm}.Capture(context.Background(), domain.Target{PaneID: "-x"})
	if !errors.Is(err, application.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestPasteArrivesAsOneBracketedPaste(t *testing.T) {
	tm := startTestTmux(t, bracketedOn)
	target := testPane(t, tm, "cat")
	keys := Keyboard{Tmux: tm}

	if err := keys.Paste(context.Background(), target, "first line\nsecond line"); err != nil {
		t.Fatal(err)
	}
	if err := (Keyboard{Tmux: tm}).Press(context.Background(), target, domain.KeyEnter); err != nil {
		t.Fatal(err)
	}
	screen := waitForText(t, tm, target, "second line")
	if strings.Count(screen, pasteStartMarker) != 1 || strings.Count(screen, pasteEndMarker) != 1 {
		t.Fatalf("paste not wrapped once:\n%s", screen)
	}
	if !strings.Contains(screen, "first line") {
		t.Fatalf("first line missing:\n%s", screen)
	}
}

func TestPasteRemovesControlsBeforeSending(t *testing.T) {
	tm := startTestTmux(t, bracketedOn)
	target := testPane(t, tm, "cat")
	if err := (Keyboard{Tmux: tm}).Paste(context.Background(), target, "safe\x1b[201~x"); err != nil {
		t.Fatal(err)
	}
	if err := (Keyboard{Tmux: tm}).Press(context.Background(), target, domain.KeyEnter); err != nil {
		t.Fatal(err)
	}
	screen := waitForText(t, tm, target, "safe")
	if strings.Count(screen, pasteEndMarker) != 1 {
		t.Fatalf("injected end marker reached the pane:\n%s", screen)
	}
}

func TestPasteIntoGonePaneSendsNothing(t *testing.T) {
	tm := startTestTmux(t, `exec cat -v`)
	target := testPane(t, tm, "cat")
	target.Command = "sleep"
	err := (Keyboard{Tmux: tm}).Paste(context.Background(), target, "should not arrive")
	if !errors.Is(err, application.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(capturePane(t, tm, target), "should not arrive") {
		t.Fatal("text reached a pane that is no longer the session")
	}
	if buffers := listBuffers(t, tm); strings.Contains(buffers, bufferNamePrefix) {
		t.Fatalf("buffer left behind: %q", buffers)
	}
}

func TestPasteToWrongPanePIDIsRefused(t *testing.T) {
	tm := startTestTmux(t, "exec cat -v")
	target := testPane(t, tm, "cat")
	target.PanePID++
	if err := (Keyboard{Tmux: tm}).Paste(context.Background(), target, "x"); !errors.Is(err, application.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestPasteIsRefusedInCopyMode(t *testing.T) {
	tm := startTestTmux(t, "exec cat -v")
	target := testPane(t, tm, "cat")
	if out, err := tm.run(context.Background(), nil, "copy-mode", targetFlag, target.PaneID); err != nil {
		t.Fatalf("copy-mode: %v %s", err, out)
	}
	keys := Keyboard{Tmux: tm}
	if err := keys.Paste(context.Background(), target, "x"); !errors.Is(err, application.ErrPaneBusy) {
		t.Fatalf("paste err = %v", err)
	}
	if err := keys.Press(context.Background(), target, domain.KeyEscape); !errors.Is(err, application.ErrPaneBusy) {
		t.Fatalf("press err = %v", err)
	}
}

func TestPressSendsNamedKeysAndChoices(t *testing.T) {
	tm := startTestTmux(t, "exec cat -v")
	target := testPane(t, tm, "cat")
	keys := Keyboard{Tmux: tm}

	if err := keys.Press(context.Background(), target, "2"); err != nil {
		t.Fatal(err)
	}
	waitForText(t, tm, target, "2")
	if err := keys.Press(context.Background(), target, domain.KeyEscape); err != nil {
		t.Fatal(err)
	}
	waitForText(t, tm, target, "^[")
}

func TestPressRejectsUnknownKeyName(t *testing.T) {
	tm := startTestTmux(t, "exec cat -v")
	target := testPane(t, tm, "cat")
	if err := (Keyboard{Tmux: tm}).Press(context.Background(), target, domain.Key("F1")); !errors.Is(err, application.ErrKeyNotAllowed) {
		t.Fatalf("err = %v", err)
	}
}

func TestPressIntoGonePaneIsNotFound(t *testing.T) {
	tm := startTestTmux(t, "exec cat -v")
	target := testPane(t, tm, "cat")
	target.Command = "sleep"
	if err := (Keyboard{Tmux: tm}).Press(context.Background(), target, domain.KeyEnter); !errors.Is(err, application.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestTmuxCommandsFailWhenTheServerIsGone(t *testing.T) {
	tm := startTestTmux(t, "exec cat -v")
	target := testPane(t, tm, "cat")
	if out, err := exec.Command("tmux", "-L", tm.Socket, "kill-server").CombinedOutput(); err != nil {
		t.Fatalf("kill-server: %v %s", err, out)
	}
	if _, err := (Screen{Tmux: tm}).Capture(context.Background(), target); !errors.Is(err, application.ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
}

func listBuffers(t *testing.T, tm Tmux) string {
	t.Helper()
	out, err := tm.run(context.Background(), nil, "list-buffers", "-F", "#{buffer_name}")
	if err != nil {
		return ""
	}
	return string(out)
}

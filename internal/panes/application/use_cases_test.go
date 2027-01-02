package application

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/panes/domain"
)

func TestViewPaneMasksScreenAndReportsQuestion(t *testing.T) {
	w := newWorld("token SECRET here\n" + questionScreen + "\n\n")
	view, err := ViewPane{Ports: w.ports(true)}.Execute(context.Background(), "s1")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(view.Screen, "SECRET") || !strings.HasPrefix(view.Screen, "token [REDACTED] here") {
		t.Errorf("screen not masked: %q", view.Screen)
	}
	if strings.HasSuffix(view.Screen, "\n") {
		t.Errorf("trailing blank lines kept: %q", view.Screen)
	}
	if view.Question == "" || view.Question != domain.Question(w.screen.text) {
		t.Errorf("question = %q", view.Question)
	}
	if view.Name != "claude-pro" || view.Tool != domain.ToolClaudeCode || view.Columns != 80 || !view.Writable {
		t.Errorf("view = %+v", view)
	}
}

func TestViewPanePassesThroughLocatorErrors(t *testing.T) {
	w := newWorld(idleScreen)
	w.locator.err = ErrNotFound
	_, err := ViewPane{Ports: w.ports(false)}.Execute(context.Background(), "s1")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestViewPaneFailsWhenCaptureFails(t *testing.T) {
	w := newWorld(idleScreen)
	w.screen.err = ErrUnavailable
	if _, err := (ViewPane{Ports: w.ports(true)}).Execute(context.Background(), "s1"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
}

func TestSendMessageIsRefusedWhenWritingIsOff(t *testing.T) {
	w := newWorld(idleScreen)
	_, err := SendMessage{Ports: w.ports(false)}.Execute(context.Background(), "u", "s1", "hi")
	if !errors.Is(err, ErrWritingOff) || w.locator.calls != 0 {
		t.Fatalf("err = %v, locator calls = %d", err, w.locator.calls)
	}
}

func TestSendMessageRejectsInvalidText(t *testing.T) {
	w := newWorld(idleScreen)
	_, err := SendMessage{Ports: w.ports(true)}.Execute(context.Background(), "u", "s1", " \x1b ")
	if !errors.Is(err, ErrEmptyText) || w.locator.calls != 0 {
		t.Fatalf("err = %v", err)
	}
	long := strings.Repeat("x", domain.MaxMessageRunes+1)
	if _, err := (SendMessage{Ports: w.ports(true)}).Execute(context.Background(), "u", "s1", long); !errors.Is(err, ErrTextTooLong) {
		t.Fatalf("long err = %v", err)
	}
}

func TestSendMessageIsBlockedWhileAQuestionIsOpen(t *testing.T) {
	w := newWorld(questionScreen)
	_, err := SendMessage{Ports: w.ports(true)}.Execute(context.Background(), "u", "s1", "hi")
	if !errors.Is(err, ErrQuestionOpen) || len(w.keyboard.pasted) != 0 || len(w.journal.inputs) != 0 {
		t.Fatalf("err = %v, pasted = %v", err, w.keyboard.pasted)
	}
}

func TestSendMessageSendsCleanTextAndJournalsMaskedText(t *testing.T) {
	w := newWorld(idleScreen)
	view, err := SendMessage{Ports: w.ports(true)}.Execute(context.Background(), "owner@x", "s1", "  run SECRET\x1b[201~ now  ")
	if err != nil {
		t.Fatal(err)
	}
	if len(w.keyboard.pasted) != 1 || w.keyboard.pasted[0] != "run SECRET[201~ now" {
		t.Errorf("pasted = %q", w.keyboard.pasted)
	}
	if len(w.journal.inputs) != 1 {
		t.Fatalf("journal = %+v", w.journal.inputs)
	}
	got := w.journal.inputs[0]
	want := Input{User: "owner@x", SessionID: "s1", Pane: "claude-pro", Summary: "run [REDACTED][201~ now", Outcome: OutcomeSent}
	if got != want {
		t.Errorf("journal = %+v, want %+v", got, want)
	}
	if w.pauses.calls != 2 || w.pauses.total != pauseAfterInput+pauseAfterPaste {
		t.Errorf("pauses = %+v", w.pauses)
	}
	if !view.Writable {
		t.Errorf("view = %+v", view)
	}
}

func TestSendMessageSendsNothingWhenJournalFails(t *testing.T) {
	w := newWorld(idleScreen)
	w.journal.err = errJournal
	_, err := SendMessage{Ports: w.ports(true)}.Execute(context.Background(), "u", "s1", "hi")
	if !errors.Is(err, errJournal) || len(w.keyboard.pasted) != 0 {
		t.Fatalf("err = %v, pasted = %v", err, w.keyboard.pasted)
	}
}

func TestSendMessageStopsWhenThePaneChangesAfterJournal(t *testing.T) {
	other := testTarget()
	other.PanePID = 999
	w := newWorld(idleScreen, testTarget(), other)
	_, err := SendMessage{Ports: w.ports(true)}.Execute(context.Background(), "u", "s1", "hi")
	if !errors.Is(err, ErrNotFound) || len(w.keyboard.pasted) != 0 {
		t.Fatalf("err = %v, pasted = %v", err, w.keyboard.pasted)
	}
}

func TestSendMessagePropagatesKeyboardErrors(t *testing.T) {
	w := newWorld(idleScreen)
	w.keyboard.err = ErrPaneBusy
	if _, err := (SendMessage{Ports: w.ports(true)}).Execute(context.Background(), "u", "s1", "hi"); !errors.Is(err, ErrPaneBusy) {
		t.Fatalf("err = %v", err)
	}
}

func TestSendMessageFailsWhenAfterCaptureFails(t *testing.T) {
	w := newWorld(idleScreen)
	ports := w.ports(true)
	ports.Screen = &failingAfterFirst{inner: w.screen}
	if _, err := (SendMessage{Ports: ports}).Execute(context.Background(), "u", "s1", "hi"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
}

type failingAfterFirst struct {
	inner *fakeScreen
	calls int
}

func (f *failingAfterFirst) Capture(ctx context.Context, target domain.Target) (Capture, error) {
	f.calls++
	if f.calls > 1 {
		return Capture{}, ErrUnavailable
	}
	return f.inner.Capture(ctx, target)
}

func TestPressKeyRejectsKeysOutsideTheWhitelist(t *testing.T) {
	w := newWorld(questionScreen)
	for _, raw := range []string{"ctrl-c", "0", "Enter", ""} {
		if _, err := (PressKey{Ports: w.ports(true)}).Execute(context.Background(), "u", "s1", raw, ""); !errors.Is(err, ErrKeyNotAllowed) {
			t.Errorf("key %q err = %v", raw, err)
		}
	}
}

func TestPressKeyNeedsTheCurrentQuestionForChoices(t *testing.T) {
	w := newWorld(questionScreen)
	if _, err := (PressKey{Ports: w.ports(true)}).Execute(context.Background(), "u", "s1", "1", ""); !errors.Is(err, ErrKeyNotAllowed) {
		t.Fatalf("digit without question err = %v", err)
	}
	if _, err := (PressKey{Ports: w.ports(true)}).Execute(context.Background(), "u", "s1", "1", "stale"); !errors.Is(err, ErrQuestionChanged) {
		t.Fatalf("stale question err = %v", err)
	}
	if len(w.keyboard.pressed) != 0 {
		t.Fatalf("keys sent: %v", w.keyboard.pressed)
	}
}

func TestPressKeyChoiceAnswersTheQuestion(t *testing.T) {
	w := newWorld(questionScreen)
	question := domain.Question(questionScreen)
	if _, err := (PressKey{Ports: w.ports(true)}).Execute(context.Background(), "u", "s1", "2", question); err != nil {
		t.Fatal(err)
	}
	if len(w.keyboard.pressed) != 1 || w.keyboard.pressed[0] != "2" {
		t.Fatalf("pressed = %v", w.keyboard.pressed)
	}
	if w.journal.inputs[0].Outcome != OutcomeAnswered {
		t.Errorf("outcome = %v", w.journal.inputs[0].Outcome)
	}
}

func TestPressKeyEscapeWorksWithoutAQuestion(t *testing.T) {
	w := newWorld(idleScreen)
	if _, err := (PressKey{Ports: w.ports(true)}).Execute(context.Background(), "u", "s1", "escape", ""); err != nil {
		t.Fatal(err)
	}
	if len(w.keyboard.pressed) != 1 || w.keyboard.pressed[0] != domain.KeyEscape {
		t.Fatalf("pressed = %v", w.keyboard.pressed)
	}
	if w.journal.inputs[0].Outcome != OutcomeCancelled || w.journal.inputs[0].Summary != "escape" {
		t.Errorf("journal = %+v", w.journal.inputs[0])
	}
}

func TestPressKeyEnterAndArrowsNeedTheCurrentQuestion(t *testing.T) {
	w := newWorld(questionScreen)
	press := PressKey{Ports: w.ports(true)}
	for _, raw := range []string{"enter", "up", "down", "2"} {
		if _, err := press.Execute(context.Background(), "u", "s1", raw, ""); !errors.Is(err, ErrKeyNotAllowed) {
			t.Errorf("%s without question err = %v", raw, err)
		}
		if _, err := press.Execute(context.Background(), "u", "s1", raw, domain.Question(questionScreen)); err != nil {
			t.Errorf("%s: %v", raw, err)
		}
	}
	if len(w.keyboard.pressed) != 4 || w.journal.inputs[0].Outcome != OutcomeAnswered || w.journal.inputs[1].Outcome != OutcomeSent {
		t.Fatalf("pressed = %v, journal = %+v", w.keyboard.pressed, w.journal.inputs)
	}
}

func TestPressKeyIsRefusedWhenTheQuestionChangesJustBefore(t *testing.T) {
	w := newWorld(questionScreen)
	w.screen.later = []string{"Delete everything?\n❯ 1. Yes\n  2. No\n"}
	_, err := PressKey{Ports: w.ports(true)}.Execute(context.Background(), "u", "s1", "1", domain.Question(questionScreen))
	if !errors.Is(err, ErrQuestionChanged) || len(w.keyboard.pressed) != 0 {
		t.Fatalf("err = %v, pressed = %v", err, w.keyboard.pressed)
	}
}

func TestSendMessageNeverPressesEnterOnAQuestionThatJustOpened(t *testing.T) {
	before := newWorld(idleScreen)
	before.screen.later = []string{questionScreen}
	_, err := SendMessage{Ports: before.ports(true)}.Execute(context.Background(), "u", "s1", "hi")
	if !errors.Is(err, ErrQuestionOpen) || len(before.keyboard.pasted) != 0 {
		t.Fatalf("before paste: err = %v, pasted = %v", err, before.keyboard.pasted)
	}
	after := newWorld(idleScreen)
	after.screen.later = []string{idleScreen, questionScreen}
	_, err = SendMessage{Ports: after.ports(true)}.Execute(context.Background(), "u", "s1", "hi")
	if !errors.Is(err, ErrPasteUnsent) || len(after.keyboard.pressed) != 0 {
		t.Fatalf("after paste: err = %v, pressed = %v", err, after.keyboard.pressed)
	}
	if last := after.journal.inputs[len(after.journal.inputs)-1]; len(after.journal.inputs) != 2 || last.Outcome != OutcomeFailed {
		t.Fatalf("journal = %+v", after.journal.inputs)
	}
}

func TestSendMessageFinishesWhenTheBrowserLeaves(t *testing.T) {
	w := newWorld(idleScreen)
	w.keyboard.onPaste = func(ctx context.Context) error { return ctx.Err() }
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (SendMessage{Ports: w.ports(true)}).Execute(ctx, "u", "s1", "hi"); err != nil || len(w.keyboard.pressed) != 1 {
		t.Fatalf("err = %v, pressed = %v", err, w.keyboard.pressed)
	}
}

func TestPressKeyIsRefusedWhenWritingIsOff(t *testing.T) {
	w := newWorld(idleScreen)
	if _, err := (PressKey{Ports: w.ports(false)}).Execute(context.Background(), "u", "s1", "escape", ""); !errors.Is(err, ErrWritingOff) {
		t.Fatalf("err = %v", err)
	}
}

func TestPressKeyJournalFailureSendsNothing(t *testing.T) {
	w := newWorld(idleScreen)
	w.journal.err = errJournal
	if _, err := (PressKey{Ports: w.ports(true)}).Execute(context.Background(), "u", "s1", "escape", ""); !errors.Is(err, errJournal) {
		t.Fatalf("err = %v", err)
	}
	if len(w.keyboard.pressed) != 0 {
		t.Fatalf("pressed = %v", w.keyboard.pressed)
	}
}

func TestLocksShareOneMutexPerSession(t *testing.T) {
	locks := &Locks{}
	first, again := locks.For("a"), locks.For("a")
	if first != again {
		t.Fatal("same session got two locks")
	}
	if first == locks.For("b") {
		t.Fatal("different sessions share a lock")
	}
}

func TestDefaultPauseIsShortButNotZero(t *testing.T) {
	if pauseAfterInput <= 0 || pauseAfterInput > time.Second {
		t.Fatalf("pause = %v", pauseAfterInput)
	}
}

func TestConcurrentSendsToOneSessionDoNotRace(t *testing.T) {
	w := newWorld(idleScreen)
	send := SendMessage{Ports: w.ports(true)}
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = send.Execute(context.Background(), "u", "s1", "hi")
		}()
	}
	wg.Wait()
	if len(w.keyboard.pasted) != 20 || len(w.journal.inputs) != 20 {
		t.Fatalf("pasted = %d, journaled = %d", len(w.keyboard.pasted), len(w.journal.inputs))
	}
}

func TestPressKeyRefusesKeysTheQuestionDoesNotOffer(t *testing.T) {
	w := newWorld(questionScreen)
	for _, raw := range []string{"3", "y"} {
		_, err := PressKey{Ports: w.ports(true)}.Execute(context.Background(), "u", "s1", raw, domain.Question(questionScreen))
		if !errors.Is(err, ErrKeyNotAllowed) || len(w.keyboard.pressed) != 0 {
			t.Errorf("%s: err = %v, pressed = %v", raw, err, w.keyboard.pressed)
		}
	}
}

func TestPressKeyAnswersAYesNoQuestion(t *testing.T) {
	const screen = "Overwrite? (y/n)"
	w := newWorld(screen)
	view, err := PressKey{Ports: w.ports(true)}.Execute(context.Background(), "u", "s1", "y", domain.Question(screen))
	if err != nil || len(w.keyboard.pressed) != 1 || w.journal.inputs[0].Outcome != OutcomeAnswered {
		t.Fatalf("err = %v, pressed = %v", err, w.keyboard.pressed)
	}
	if strings.Join(view.Keys, " ") != "y n enter" {
		t.Errorf("keys = %v", view.Keys)
	}
}

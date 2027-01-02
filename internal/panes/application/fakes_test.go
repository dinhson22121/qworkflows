package application

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/dinhson22121/qworkflows/internal/panes/domain"
)

var errJournal = errors.New("audit disk full")

type fakeLocator struct {
	targets []domain.Target
	err     error
	calls   int
}

func (f *fakeLocator) Find(context.Context, string) (domain.Target, error) {
	f.calls++
	if f.err != nil {
		return domain.Target{}, f.err
	}
	if f.calls > len(f.targets) {
		return f.targets[len(f.targets)-1], nil
	}
	return f.targets[f.calls-1], nil
}

type fakeScreen struct {
	text    string
	later   []string
	columns int
	err     error
	calls   int
}

func (f *fakeScreen) Capture(context.Context, domain.Target) (Capture, error) {
	text := f.text
	if f.calls > 0 && f.calls <= len(f.later) {
		text = f.later[f.calls-1]
	}
	f.calls++
	return Capture{Text: text, Columns: f.columns}, f.err
}

type fakeKeyboard struct {
	pasted  []string
	pressed []domain.Key
	err     error
	onPaste func(context.Context) error
}

func (f *fakeKeyboard) Paste(ctx context.Context, _ domain.Target, text string) error {
	f.pasted = append(f.pasted, text)
	if f.onPaste != nil {
		return f.onPaste(ctx)
	}
	return f.err
}

func (f *fakeKeyboard) Press(_ context.Context, _ domain.Target, key domain.Key) error {
	f.pressed = append(f.pressed, key)
	return f.err
}

type fakeJournal struct {
	inputs []Input
	err    error
}

func (f *fakeJournal) Record(input Input) error {
	if f.err != nil {
		return f.err
	}
	f.inputs = append(f.inputs, input)
	return nil
}

type pauses struct {
	total time.Duration
	calls int
}

func (p *pauses) pause(d time.Duration) {
	p.total += d
	p.calls++
}

func redactSecret(text string) string {
	return strings.ReplaceAll(text, "SECRET", "[REDACTED]")
}

type world struct {
	locator  *fakeLocator
	screen   *fakeScreen
	keyboard *fakeKeyboard
	journal  *fakeJournal
	pauses   *pauses
}

func newWorld(text string, targets ...domain.Target) world {
	if len(targets) == 0 {
		targets = []domain.Target{testTarget()}
	}
	return world{
		locator:  &fakeLocator{targets: targets},
		screen:   &fakeScreen{text: text, columns: 80},
		keyboard: &fakeKeyboard{},
		journal:  &fakeJournal{},
		pauses:   &pauses{},
	}
}

func (w world) ports(writable bool) Ports {
	return Ports{
		Locator:  w.locator,
		Screen:   w.screen,
		Keyboard: w.keyboard,
		Journal:  w.journal,
		Redact:   redactSecret,
		Pause:    w.pauses.pause,
		Locks:    &Locks{},
		Writable: writable,
	}
}

func testTarget() domain.Target {
	return domain.Target{PaneID: "%3", Name: "claude-pro", PanePID: 100, SessionPID: 200, Command: "claude", Tool: domain.ToolClaudeCode}
}

const idleScreen = "output\nprompt> \n\n"

const questionScreen = "Do you want to proceed?\n❯ 1. Yes\n  2. No\n"

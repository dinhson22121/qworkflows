package application

import (
	"context"
	"errors"
	"hash/fnv"
	"strings"
	"sync"
	"time"

	"github.com/dinhson22121/qworkflows/internal/panes/domain"
)

var (
	ErrNotFound        = errors.New("no pane runs this agent")
	ErrUnavailable     = errors.New("tmux is unavailable")
	ErrWritingOff      = errors.New("writing to panes is off")
	ErrQuestionOpen    = errors.New("a question is open in the pane")
	ErrPasteUnsent     = errors.New("text was pasted but not sent")
	ErrQuestionChanged = errors.New("the question is no longer open")
	ErrKeyNotAllowed   = errors.New("key is not allowed")
	ErrPaneBusy        = errors.New("pane is in copy mode")
	ErrEmptyText       = domain.ErrEmptyText
	ErrTextTooLong     = domain.ErrTextTooLong
)

type Capture struct {
	Text    string
	Columns int
}

type Locator interface {
	Find(ctx context.Context, sessionID string) (domain.Target, error)
}

type Screen interface {
	Capture(ctx context.Context, target domain.Target) (Capture, error)
}

type Keyboard interface {
	Paste(ctx context.Context, target domain.Target, text string) error
	Press(ctx context.Context, target domain.Target, key domain.Key) error
}

type Outcome string

const (
	OutcomeSent      Outcome = "sent"
	OutcomeAnswered  Outcome = "answered"
	OutcomeCancelled Outcome = "cancelled"
	OutcomeFailed    Outcome = "failed"
)

type Input struct {
	User      string
	SessionID string
	Pane      string
	Summary   string
	Outcome   Outcome
}

type Journal interface {
	Record(input Input) error
}

type Redactor func(string) string

type Pauser func(time.Duration)

type Ports struct {
	Locator  Locator
	Screen   Screen
	Keyboard Keyboard
	Journal  Journal
	Redact   Redactor
	Pause    Pauser
	Locks    *Locks
	Writable bool
}

const lockStripes = 64

type Locks struct {
	stripes [lockStripes]sync.Mutex
}

func (l *Locks) For(sessionID string) *sync.Mutex {
	sum := fnv.New32a()
	_, _ = sum.Write([]byte(sessionID))
	return &l.stripes[sum.Sum32()%lockStripes]
}

type PaneView struct {
	Name     string
	Screen   string
	Columns  int
	Writable bool
	Question string
	Keys     []string
	Tool     string
}

func viewOf(target domain.Target, raw Capture, redact Redactor, writable bool) PaneView {
	question := domain.ReadQuestion(raw.Text)
	keys := make([]string, 0, len(question.Keys))
	for _, key := range question.Keys {
		keys = append(keys, string(key))
	}
	return PaneView{
		Name:     target.Name,
		Screen:   trimBlankTail(redact(raw.Text)),
		Columns:  raw.Columns,
		Writable: writable,
		Question: question.ID,
		Keys:     keys,
		Tool:     target.Tool,
	}
}

func trimBlankTail(text string) string {
	lines := strings.Split(text, "\n")
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

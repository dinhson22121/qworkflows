package application

import (
	"slices"
	"sync"
	"time"

	"github.com/dinhson22121/qworkflows/internal/companion/domain"
)

const maxLines = 20

type LineRole string

const (
	LineOwner     LineRole = "owner"
	LineCompanion LineRole = "companion"
	LineNotice    LineRole = "notice"
)

type Line struct {
	Role    LineRole
	Text    string
	Gesture domain.Gesture
	Mood    domain.Mood
	Draft   *domain.Draft
	At      time.Time
}

type transcript struct {
	mu    sync.Mutex
	lines map[string][]Line
}

func (t *transcript) add(user string, line Line) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.lines == nil {
		t.lines = map[string][]Line{}
	}
	lines := append(t.lines[user], line)
	t.lines[user] = lines[max(len(lines)-maxLines, 0):]
}

func (t *transcript) of(user string) []Line {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Clone(t.lines[user])
}

type Status struct {
	Used  int64
	Limit int64
	Busy  bool
	Lines []Line
}

func (h *Harness) Status(user string) Status {
	return Status{Used: h.Used(), Limit: h.budget.DailyTokens, Busy: len(h.turn) > 0, Lines: h.transcript.of(user)}
}

func (h *Harness) record(user, kind string, role LineRole, reply domain.Reply, meter domain.Meter) {
	if role != "" {
		h.transcript.add(user, Line{Role: role, Text: reply.Text, Gesture: reply.Gesture, Mood: reply.Mood, Draft: reply.Draft, At: h.clock.Now()})
	}
	if h.audit != nil && meter.Steps > 0 {
		h.audit.Turn(user, kind, meter)
	}
}

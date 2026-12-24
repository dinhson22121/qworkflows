package application

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/dinhson22121/qworkflows/internal/companion/domain"
)

const (
	MaxNoticesPerHour = 4
	MinNoticeGap      = 5 * time.Minute
	noticeWindow      = time.Hour
)

type NoticeInput struct {
	Events []Event
	Lang   string
}

type NoticeOutput struct {
	Reply      domain.Reply
	Meter      domain.Meter
	Fallback   FallbackReason
	Suppressed bool
	EventCount int
}

type Notice struct {
	harness *Harness
	mu      sync.Mutex
	sentAt  []time.Time
}

func NewNotice(harness *Harness) *Notice {
	return &Notice{harness: harness}
}

func (n *Notice) Execute(ctx context.Context, in NoticeInput) NoticeOutput {
	valid := filterValidEvents(in.Events)
	if len(valid) == 0 {
		return NoticeOutput{Suppressed: true}
	}
	now := n.harness.clock.Now()
	if !n.allowAndRecord(now) {
		return NoticeOutput{Suppressed: true, EventCount: len(valid)}
	}
	messages := make([]domain.Turn, 0, 2)
	if noteTurn, ok := n.harness.loadNotesTurn(ctx); ok {
		messages = append(messages, noteTurn)
	}
	summary := n.formatEvents(valid)
	messages = append(messages, domain.Turn{
		Role:    domain.RoleUser,
		Content: summary,
	})
	reply, meter, fb := n.harness.runLoop(ctx, in.Lang, messages)
	return NoticeOutput{
		Reply:      reply,
		Meter:      meter,
		Fallback:   fb,
		Suppressed: false,
		EventCount: len(valid),
	}
}

func (n *Notice) allowAndRecord(now time.Time) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	cutoff := now.Add(-noticeWindow)
	kept := n.sentAt[:0]
	for _, ts := range n.sentAt {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	n.sentAt = kept
	if len(n.sentAt) >= MaxNoticesPerHour {
		return false
	}
	if len(n.sentAt) > 0 && now.Sub(n.sentAt[len(n.sentAt)-1]) < MinNoticeGap {
		return false
	}
	n.sentAt = append(n.sentAt, now)
	return true
}

func (n *Notice) formatEvents(events []Event) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Workspace events (%d) to summarize in one short notice:\n", len(events))
	for _, ev := range events {
		subj := n.harness.redact(strings.TrimSpace(ev.Subject))
		detail := n.harness.redact(strings.TrimSpace(ev.Detail))
		line := fmt.Sprintf("- [%s] %s: %s", ev.Kind, subj, detail)
		b.WriteString(domain.TruncateRunes(line, 240))
		b.WriteByte('\n')
	}
	return WrapUntrustedData("workspace_events", b.String(), MaxLookRunes)
}

func filterValidEvents(events []Event) []Event {
	out := make([]Event, 0, len(events))
	for _, ev := range events {
		if ev.Kind.Valid() {
			out = append(out, ev)
		}
	}
	return out
}

package application

import (
	"context"
	"strings"

	"github.com/dinhson22121/qworkflows/internal/companion/domain"
)

type TalkInput struct {
	User    string
	Message string
	Lang    string
}

type TalkOutput struct {
	Question string
	Reply    domain.Reply
	Meter    domain.Meter
	Fallback FallbackReason
	Busy     bool
}

type Talk struct {
	harness *Harness
}

func NewTalk(harness *Harness) *Talk {
	return &Talk{harness: harness}
}

func (t *Talk) Execute(ctx context.Context, in TalkInput) TalkOutput {
	h := t.harness
	msg := strings.TrimSpace(h.redact(in.Message))
	if msg == "" {
		var meter domain.Meter
		return TalkOutput{Reply: h.makeFallback(in.Lang, FallbackError, meter), Meter: meter, Fallback: FallbackError}
	}
	if !h.acquire() {
		return TalkOutput{Busy: true}
	}
	defer h.release()
	var messages []domain.Turn
	if noteTurn, ok := h.loadNotesTurn(ctx); ok {
		messages = append(messages, noteTurn)
	}
	messages = append(messages, h.historyTurns(in.User)...)
	messages = append(messages, domain.Turn{Role: domain.RoleUser, Content: msg})
	h.transcript.add(in.User, Line{Role: LineOwner, Text: msg, At: h.clock.Now()})
	reply, meter, fb := h.runLoop(WithUser(ctx, in.User), in.Lang, messages)
	h.record(in.User, "talk", LineCompanion, reply, meter)
	return TalkOutput{Question: msg, Reply: reply, Meter: meter, Fallback: fb}
}

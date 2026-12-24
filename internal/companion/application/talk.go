package application

import (
	"context"
	"strings"

	"github.com/dinhson22121/qworkflows/internal/companion/domain"
)

type TalkInput struct {
	Message string
	Lang    string
}

type TalkOutput struct {
	Reply    domain.Reply
	Meter    domain.Meter
	Fallback FallbackReason
}

type Talk struct {
	harness *Harness
}

func NewTalk(harness *Harness) *Talk {
	return &Talk{harness: harness}
}

func (t *Talk) Execute(ctx context.Context, in TalkInput) TalkOutput {
	msg := strings.TrimSpace(t.harness.redact(in.Message))
	if msg == "" {
		var meter domain.Meter
		return TalkOutput{
			Reply:    t.harness.makeFallback(in.Lang, FallbackError, meter),
			Meter:    meter,
			Fallback: FallbackError,
		}
	}
	messages := make([]domain.Turn, 0, 2)
	if noteTurn, ok := t.harness.loadNotesTurn(ctx); ok {
		messages = append(messages, noteTurn)
	}
	messages = append(messages, domain.Turn{
		Role:    domain.RoleUser,
		Content: msg,
	})
	reply, meter, fb := t.harness.runLoop(ctx, in.Lang, messages)
	return TalkOutput{
		Reply:    reply,
		Meter:    meter,
		Fallback: fb,
	}
}

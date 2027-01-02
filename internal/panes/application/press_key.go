package application

import (
	"context"

	"github.com/dinhson22121/qworkflows/internal/panes/domain"
)

type PressKey struct {
	Ports
}

func (p PressKey) Execute(ctx context.Context, user, sessionID, rawKey, question string) (PaneView, error) {
	if !p.Writable {
		return PaneView{}, ErrWritingOff
	}
	key, ok := domain.ParseKey(rawKey)
	if !ok {
		return PaneView{}, ErrKeyNotAllowed
	}
	if key.NeedsQuestion() && question == "" {
		return PaneView{}, ErrKeyNotAllowed
	}
	return p.deliver(ctx, sessionID, action{
		input: Input{User: user, SessionID: sessionID, Summary: string(key), Outcome: outcomeOf(key)},
		check: func(raw Capture) error {
			open := domain.ReadQuestion(raw.Text)
			switch {
			case !key.NeedsQuestion():
				return nil
			case open.ID != question:
				return ErrQuestionChanged
			case !open.Accepts(key):
				return ErrKeyNotAllowed
			}
			return nil
		},
		send: func(ctx context.Context, target domain.Target) error {
			return p.Keyboard.Press(ctx, target, key)
		},
	})
}

func outcomeOf(key domain.Key) Outcome {
	switch {
	case key == domain.KeyEscape:
		return OutcomeCancelled
	case key.IsLiteral(), key == domain.KeyEnter:
		return OutcomeAnswered
	default:
		return OutcomeSent
	}
}

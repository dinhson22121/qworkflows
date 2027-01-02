package application

import (
	"context"

	"github.com/dinhson22121/qworkflows/internal/panes/domain"
)

type SendMessage struct {
	Ports
}

func (s SendMessage) Execute(ctx context.Context, user, sessionID, text string) (PaneView, error) {
	if !s.Writable {
		return PaneView{}, ErrWritingOff
	}
	clean, err := domain.CleanMessage(text)
	if err != nil {
		return PaneView{}, err
	}
	return s.deliver(ctx, sessionID, action{
		input: Input{User: user, SessionID: sessionID, Summary: s.Redact(clean), Outcome: OutcomeSent},
		check: requireNoQuestion,
		send: func(ctx context.Context, target domain.Target) error {
			return s.pasteAndEnter(ctx, target, clean)
		},
	})
}

func (s SendMessage) pasteAndEnter(ctx context.Context, target domain.Target, text string) error {
	if err := s.Keyboard.Paste(ctx, target, text); err != nil {
		return err
	}
	s.Pause(pauseAfterPaste)
	raw, err := s.Screen.Capture(ctx, target)
	if err != nil {
		return err
	}
	if err := requireNoQuestion(raw); err != nil {
		return err
	}
	return s.Keyboard.Press(ctx, target, domain.KeyEnter)
}

func requireNoQuestion(raw Capture) error {
	if domain.Question(raw.Text) != "" {
		return ErrQuestionOpen
	}
	return nil
}

package application

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

type SendMessage struct {
	Sessions *Sessions
}

func (c SendMessage) Execute(user, id, text string) error {
	trimmed := strings.TrimSpace(text)
	if err := validateMessage(trimmed); err != nil {
		return err
	}
	sess, err := c.Sessions.lookupOwned(user, id)
	if err != nil {
		return err
	}
	proc, err := beginTurn(sess, trimmed)
	if err != nil {
		return err
	}
	if err := proc.Send(trimmed); err != nil {
		failTurn(sess)
		return fmt.Errorf("send message to lead process: %w", err)
	}
	return nil
}

func validateMessage(text string) error {
	switch {
	case text == "":
		return ErrEmptyText
	case utf8.RuneCountInString(text) > MaxMessageRunes:
		return ErrTextTooLong
	default:
		return nil
	}
}

func beginTurn(sess *session, text string) (Process, error) {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if sess.state == domain.StateStopped {
		return nil, ErrSessionStopped
	}
	if sess.proc == nil {
		return nil, ErrLeadNotReady
	}
	sess.emitLocked(domain.ChatEvent{Kind: domain.EventUser, Text: text})
	updateStateLocked(sess, domain.StateBusy)
	return sess.proc, nil
}

func failTurn(sess *session) {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	sess.emitLocked(domain.ChatEvent{Kind: domain.EventError, Text: "failed to send message to lead process"})
	updateStateLocked(sess, domain.StateIdle)
}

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
	sess, err := c.Sessions.lookupOwned(normaliseUser(user), id)
	if err != nil {
		return err
	}
	changed, err := sendTurnMessage(sess, trimmed, c.Sessions.redacted)
	if changed {
		c.Sessions.notifyListChanged()
	}
	return err
}

func sendTurnMessage(sess *session, text string, redact Redactor) (bool, error) {
	sess.sendMu.Lock()
	defer sess.sendMu.Unlock()
	proc, err := beginTurn(sess, text, redact)
	if err != nil {
		return false, err
	}
	if err := proc.Send(text); err != nil {
		failTurn(sess)
		return true, fmt.Errorf("send message to lead process: %w", err)
	}
	return true, nil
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

func beginTurn(sess *session, text string, redact Redactor) (Process, error) {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	switch {
	case sess.state == domain.StateStopped:
		return nil, ErrSessionStopped
	case sess.state == domain.StateStarting:
		return nil, ErrLeadNotReady
	case isBusy(sess.state):
		return nil, ErrLeadBusy
	}
	sess.turnActive = true
	updateStateLocked(sess, domain.StateBusy)
	if sess.title == "" {
		sess.title = threadTitle(text, redact)
	}
	sess.emitLocked(domain.ChatEvent{Kind: domain.EventUser, Text: text})
	return sess.proc, nil
}

func isBusy(state domain.SessionState) bool {
	return state == domain.StateBusy || state == domain.StateWaitingApproval
}

func failTurn(sess *session) {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	sess.turnActive = false
	updateStateLocked(sess, domain.StateIdle)
	sess.emitLocked(domain.ChatEvent{Kind: domain.EventError, Text: "failed to send message to lead process"})
}

const (
	maxTitleRunes       = 80
	redactedPlaceholder = "[REDACTED]"
)

func threadTitle(text string, redact Redactor) string {
	if redact != nil {
		text = redact(text)
	}
	line := strings.Join(strings.Fields(text), " ")
	if strings.Trim(strings.ReplaceAll(line, redactedPlaceholder, ""), " ·-") == "" {
		return ""
	}
	if utf8.RuneCountInString(line) > maxTitleRunes {
		line = string([]rune(line)[:maxTitleRunes]) + "…"
	}
	return line
}

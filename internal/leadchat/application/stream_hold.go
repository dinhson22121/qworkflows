package application

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

const (
	holdBackRunes = 64
	maxHoldRunes  = 4096
)

func (s *Sessions) holdDelta(sess *session, text string) {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	release, keep := splitHeld(sess.held + text)
	sess.held = keep
	s.emitDeltaLocked(sess, release)
}

func (s *Sessions) flushHeld(sess *session) {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	release := sess.held
	sess.held = ""
	s.emitDeltaLocked(sess, release)
}

func (s *Sessions) emitDeltaLocked(sess *session, text string) {
	if text == "" {
		return
	}
	sess.emitLocked(domain.ChatEvent{Kind: domain.EventAssistantDelta, Text: s.redacted(text)})
}

func splitHeld(held string) (release, keep string) {
	limit := holdStart(held)
	if limit == 0 {
		return "", held
	}
	if cut := boundaryCut(held[:limit]); cut > 0 {
		return held[:cut], held[cut:]
	}
	if utf8.RuneCountInString(held) > maxHoldRunes {
		return held[:limit], held[limit:]
	}
	return "", held
}

func holdStart(text string) int {
	start := len(text)
	for range holdBackRunes {
		if start == 0 {
			return 0
		}
		_, width := utf8.DecodeLastRuneInString(text[:start])
		start -= width
	}
	return start
}

func boundaryCut(prefix string) int {
	index := strings.LastIndexFunc(prefix, unicode.IsSpace)
	if index < 0 {
		return 0
	}
	_, width := utf8.DecodeRuneInString(prefix[index:])
	return index + width
}

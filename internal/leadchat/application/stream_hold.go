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
	maxPemRunes   = 262144
	pemBegin      = "-----BEGIN"
	pemEnd        = "-----END"
	pemFence      = "-----"
)

func (s *Sessions) holdDelta(sess *session, text string) {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	release, keep := splitHeld(sess.held+text, s.redacted)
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

func splitHeld(held string, redact func(string) string) (release, keep string) {
	if begin := strings.Index(held, pemBegin); begin >= 0 {
		return splitPemHeld(held, begin)
	}
	limit := holdStart(held)
	if limit == 0 {
		return "", held
	}
	if cut := boundaryCut(held[:limit]); cut > 0 {
		return held[:cut], held[cut:]
	}
	if utf8.RuneCountInString(held) > maxHoldRunes {
		return splitForced(held, limit, redact)
	}
	return "", held
}

func splitForced(held string, limit int, redact func(string) string) (release, keep string) {
	cut := limit
	for cut > 0 && !redactsConsistently(held, cut, redact) {
		cut = stepBack(held, cut, holdBackRunes)
	}
	if cut == 0 && utf8.RuneCountInString(held) > maxPemRunes {
		return held, ""
	}
	return held[:cut], held[cut:]
}

func redactsConsistently(held string, cut int, redact func(string) string) bool {
	return redact(held) == redact(held[:cut])+redact(held[cut:])
}

func stepBack(text string, from, runes int) int {
	for range runes {
		if from == 0 {
			return 0
		}
		_, width := utf8.DecodeLastRuneInString(text[:from])
		from -= width
	}
	return from
}

func splitPemHeld(held string, begin int) (release, keep string) {
	if end := pemBlockEnd(held, begin); end >= 0 {
		return held[:end], held[end:]
	}
	if utf8.RuneCountInString(held[begin:]) > maxPemRunes {
		return held, ""
	}
	return held[:begin], held[begin:]
}

func pemBlockEnd(held string, begin int) int {
	bodyStart := begin + len(pemBegin)
	endAt := strings.Index(held[bodyStart:], pemEnd)
	if endAt < 0 {
		return -1
	}
	afterEnd := bodyStart + endAt + len(pemEnd)
	closing := strings.Index(held[afterEnd:], pemFence)
	if closing < 0 {
		return -1
	}
	return afterEnd + closing + len(pemFence)
}

func holdStart(text string) int {
	return stepBack(text, len(text), holdBackRunes)
}

func boundaryCut(prefix string) int {
	index := strings.LastIndexFunc(prefix, unicode.IsSpace)
	if index < 0 {
		return 0
	}
	_, width := utf8.DecodeRuneInString(prefix[index:])
	return index + width
}

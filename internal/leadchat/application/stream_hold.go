package application

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

const (
	holdBackRunes   = 64
	maxHoldRunes    = 4096
	maxPemRunes     = 262144
	pemBegin        = "-----BEGIN"
	pemEnd          = "-----END"
	pemFence        = "-----"
	maxBackoffSteps = 8
)

func (s *Sessions) holdDelta(sess *session, text string) {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	release, keep, failedAt := splitHeldFrom(sess.held+text, s.redacted, sess.forcedAttemptLen)
	sess.held = keep
	sess.forcedAttemptLen = failedAt
	s.emitDeltaLocked(sess, release)
}

func (s *Sessions) flushHeld(sess *session) {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	release := sess.held
	sess.held = ""
	sess.forcedAttemptLen = 0
	s.emitDeltaLocked(sess, release)
}

func (s *Sessions) emitDeltaLocked(sess *session, text string) {
	if text == "" {
		return
	}
	sess.emitLocked(domain.ChatEvent{Kind: domain.EventAssistantDelta, Text: s.redacted(text)})
}

func splitHeld(held string, redact func(string) string) (release, keep string) {
	release, keep, _ = splitHeldFrom(held, redact, 0)
	return release, keep
}

func splitHeldFrom(held string, redact func(string) string, lastAttempt int) (release, keep string, failedAt int) {
	if begin := strings.Index(held, pemBegin); begin >= 0 {
		release, keep = splitPemHeld(held, begin)
		return release, keep, 0
	}
	limit := holdStart(held)
	if limit == 0 {
		return "", held, 0
	}
	if cut := consistentBoundaryCut(held, limit, redact); cut > 0 {
		return held[:cut], held[cut:], 0
	}
	if runes := utf8.RuneCountInString(held); runes > maxHoldRunes {
		return splitForced(held, limit, runes, lastAttempt, redact)
	}
	return "", held, 0
}

func splitForced(held string, limit, runes, lastAttempt int, redact func(string) string) (release, keep string, failedAt int) {
	if runes > maxPemRunes {
		return held, "", 0
	}
	if lastAttempt > 0 && runes < lastAttempt+maxHoldRunes {
		return "", held, lastAttempt
	}
	cut := limit
	for step := 0; step < maxBackoffSteps && cut > 0 && !redactsConsistently(held, cut, redact); step++ {
		cut = stepBack(held, cut, holdBackRunes)
	}
	if cut == 0 || !redactsConsistently(held, cut, redact) {
		return "", held, runes
	}
	return held[:cut], held[cut:], 0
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

func consistentBoundaryCut(held string, limit int, redact func(string) string) int {
	prefix := held[:limit]
	for _, cut := range []int{boundaryCut(prefix), lineCut(prefix)} {
		if cut > 0 && redactsConsistently(held, cut, redact) {
			return cut
		}
	}
	return 0
}

func lineCut(prefix string) int {
	return strings.LastIndexByte(prefix, '\n') + 1
}

func boundaryCut(prefix string) int {
	index := strings.LastIndexFunc(prefix, unicode.IsSpace)
	if index < 0 {
		return 0
	}
	_, width := utf8.DecodeRuneInString(prefix[index:])
	return index + width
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

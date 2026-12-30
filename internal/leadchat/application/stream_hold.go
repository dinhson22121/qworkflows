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
	release, keep, failedAt, openPem := splitHeldFrom(s.reanchorPemLocked(sess, text), s.lineOf(sess), sess.forcedAttemptLen)
	sess.held = keep
	sess.forcedAttemptLen = failedAt
	switch {
	case openPem != "":
		sess.openPem = openPem
	case !strings.Contains(keep, pemBegin):
		sess.openPem = ""
	}
	s.emitDeltaLocked(sess, release)
	sess.line = s.lineOf(sess).After(release)
}

func (s *Sessions) lineOf(sess *session) CommandLine {
	if sess.line == nil {
		return s.line
	}
	return sess.line
}

func (s *Sessions) reanchorPemLocked(sess *session, text string) string {
	combined := sess.held + text
	if sess.openPem == "" || strings.Contains(combined, pemBegin) {
		return combined
	}
	anchored := sess.openPem + combined
	if s.redacted(anchored) == anchored {
		sess.openPem = ""
		return combined
	}
	return anchored
}

func (s *Sessions) flushHeld(sess *session) {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	release := sess.held
	sess.held = ""
	sess.forcedAttemptLen = 0
	sess.openPem = ""
	s.emitDeltaLocked(sess, release)
	sess.line = nil
}

func (s *Sessions) emitDeltaLocked(sess *session, text string) {
	if text == "" || sess.state == domain.StateStopped {
		return
	}
	sess.emitLocked(domain.ChatEvent{Kind: domain.EventAssistantDelta, Text: s.lineOf(sess).Redact(text)})
}

func splitHeld(held string, line CommandLine) (release, keep string) {
	release, keep, _, _ = splitHeldFrom(held, line, 0)
	return release, keep
}

func splitHeldFrom(held string, line CommandLine, lastAttempt int) (release, keep string, failedAt int, openPem string) {
	start, open := line.Open(held)
	if begin := strings.Index(held, pemBegin); begin >= 0 && (!open || begin <= start) {
		release, keep, openPem = splitPemHeld(held, begin)
		if !cutsThroughCommand(held, release, keep, line) {
			return release, keep, 0, openPem
		}
	}
	if open {
		release, keep = splitAtCommand(held, start, line)
		return release, keep, 0, ""
	}
	limit := holdStart(held)
	if limit == 0 {
		return "", held, 0, ""
	}
	if cut := consistentBoundaryCut(held, limit, line); cut > 0 {
		return held[:cut], held[cut:], 0, ""
	}
	if runes := utf8.RuneCountInString(held); runes > maxHoldRunes {
		return splitForced(held, limit, runes, lastAttempt, line)
	}
	return "", held, 0, ""
}

func cutsThroughCommand(held, release, keep string, line CommandLine) bool {
	return release != "" && keep != "" && !strings.HasPrefix(keep, pemBegin) && !redactsConsistently(held, len(release), line)
}

func splitAtCommand(held string, start int, line CommandLine) (string, string) {
	if start > 0 && redactsConsistently(held, start, line) {
		return held[:start], held[start:]
	}
	return "", held
}

func splitForced(held string, limit, runes, lastAttempt int, line CommandLine) (string, string, int, string) {
	if lastAttempt > 0 && runes < lastAttempt+maxHoldRunes {
		return "", held, lastAttempt, ""
	}
	cut := limit
	for step := 0; step < maxBackoffSteps && cut > 0 && !redactsConsistently(held, cut, line); step++ {
		cut = stepBack(held, cut, holdBackRunes)
	}
	if cut == 0 || !redactsConsistently(held, cut, line) {
		if runes > maxPemRunes {
			return releaseOverCap(held, limit)
		}
		return "", held, runes, ""
	}
	return held[:cut], held[cut:], 0, ""
}

func releaseOverCap(held string, limit int) (string, string, int, string) {
	return held[:limit], held[limit:], 0, ""
}

func splitPemHeld(held string, begin int) (release, keep, openPem string) {
	if end := pemBlockEnd(held, begin); end >= 0 {
		return held[:end], held[end:], ""
	}
	if utf8.RuneCountInString(held[begin:]) > maxPemRunes {
		return held, "", pemHeader(held, begin)
	}
	return held[:begin], held[begin:], ""
}

func pemHeader(held string, begin int) string {
	after := begin + len(pemBegin)
	idx := strings.Index(held[after:], pemFence)
	if idx < 0 {
		return ""
	}
	return held[begin : after+idx+len(pemFence)]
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

func consistentBoundaryCut(held string, limit int, line CommandLine) int {
	prefix := held[:limit]
	for _, cut := range []int{boundaryCut(prefix), lineCut(prefix)} {
		if cut > 0 && redactsConsistently(held, cut, line) {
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

func redactsConsistently(held string, cut int, line CommandLine) bool {
	return line.Redact(held) == line.Redact(held[:cut])+line.After(held[:cut]).Redact(held[cut:])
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

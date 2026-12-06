package domain

import (
	"regexp"
	"slices"
	"strings"
)

const RedactedMarker = "[REDACTED]"

const assignmentValueStops = " \t\r\n\"'&,"

var sensitiveFragments = []string{
	"token", "secret", "password", "passwd", "apikey", "accesskey", "privatekey",
	"credential", "session", "cookie", "authorization",
}

var sensitiveSegments = []string{"auth", "oauth"}

var keySeparators = strings.NewReplacer("_", "", "-", "")

type rule struct {
	pattern     *regexp.Regexp
	replacement string
}

var tokenRules = []rule{
	{regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?(?:-----END [A-Z0-9 ]*PRIVATE KEY-----|\z)`), RedactedMarker},
	{regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{16,}`), RedactedMarker},
	{regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{20,}`), RedactedMarker},
	{regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{20,}`), RedactedMarker},
	{regexp.MustCompile(`\bxox[abprs]-[A-Za-z0-9-]{10,}`), RedactedMarker},
	{regexp.MustCompile(`\bAKIA[0-9A-Z]{16}`), RedactedMarker},
	{regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{30,}`), RedactedMarker},
	{regexp.MustCompile(`\beyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`), RedactedMarker},
	{regexp.MustCompile(`((?i:\bBearer)[ \t]+)[A-Za-z0-9._~+/=-]{8,}`), "${1}" + RedactedMarker},
}

var (
	jsonKeyPattern       = regexp.MustCompile(`"([A-Za-z0-9_-]+)"([ \t]*:[ \t]*")`)
	assignmentKeyPattern = regexp.MustCompile(`([A-Za-z0-9_-]+)([ \t]*[=:][ \t]*["']?)`)
)

func Redact(text string) string {
	for _, rule := range tokenRules {
		text = rule.pattern.ReplaceAllString(text, rule.replacement)
	}
	text = redactKeyedValues(text, jsonKeyPattern, jsonValueEnd)
	return redactKeyedValues(text, assignmentKeyPattern, assignmentValueEnd)
}

func redactKeyedValues(text string, keyed *regexp.Regexp, valueEnd func(string, int) int) string {
	var b strings.Builder
	last := 0
	for _, m := range keyed.FindAllStringSubmatchIndex(text, -1) {
		start, end := m[1], valueEnd(text, m[1])
		if m[0] < last || end == start || !isSensitiveKey(text[m[2]:m[3]]) {
			continue
		}
		b.WriteString(text[last:start])
		b.WriteString(RedactedMarker)
		last = end
	}
	b.WriteString(text[last:])
	return b.String()
}

func jsonValueEnd(text string, start int) int {
	closing := strings.IndexByte(text[start:], '"')
	if closing < 0 {
		return start
	}
	return start + closing
}

func assignmentValueEnd(text string, start int) int {
	end := start
	for end < len(text) && !strings.ContainsRune(assignmentValueStops, rune(text[end])) {
		end++
	}
	return end
}

func isSensitiveKey(key string) bool {
	lower := strings.ToLower(key)
	normalized := keySeparators.Replace(lower)
	if slices.ContainsFunc(sensitiveFragments, func(fragment string) bool {
		return strings.Contains(normalized, fragment)
	}) {
		return true
	}
	return slices.ContainsFunc(strings.FieldsFunc(lower, isKeySeparator), func(segment string) bool {
		return slices.Contains(sensitiveSegments, segment)
	})
}

func isKeySeparator(r rune) bool {
	return r == '_' || r == '-'
}

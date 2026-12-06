package domain

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

const RedactedMarker = "[REDACTED]"

const (
	equalsValueStops = " \t\r\n&"
	lineBreaks       = "\r\n"
	escapeChar       = '\\'
)

var sensitiveFragments = []string{
	"token", "secret", "password", "passwd", "apikey", "accesskey", "privatekey",
	"credential", "session", "cookie", "authorization",
}

var sensitiveSegments = []string{"auth", "oauth", "pass", "pwd", "pw"}

var authorizationSchemes = []string{"basic", "digest", "bearer", "negotiate", "ntlm", "token", "oauth", "hawk"}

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

const jsonScalarStops = ",}] \t\r\n"

const keyPattern = `([A-Za-z0-9_.\[\]-]+)`

var (
	jsonKeyPattern    = regexp.MustCompile(`"` + keyPattern + `"[ \t]*:[ \t]*(")`)
	jsonRawKeyPattern = regexp.MustCompile(`"` + keyPattern + `"[ \t]*:[ \t]*()`)
	equalsKeyPattern  = regexp.MustCompile(keyPattern + `[ \t]*=[ \t]*(["']?)`)
	colonKeyPattern   = regexp.MustCompile(keyPattern + `[ \t]*:[ \t]*(["']?)`)
)

func RedactTokens(text string) (string, bool) {
	redacted := applyTokenRules(text)
	return redacted, redacted != text
}

func applyTokenRules(text string) string {
	for _, rule := range tokenRules {
		text = rule.pattern.ReplaceAllString(text, rule.replacement)
	}
	return text
}

func Redact(text string) string {
	text = applyTokenRules(text)
	text = redactKeyedValues(text, jsonKeyPattern, quotedValueEnd)
	text = redactKeyedValues(text, jsonRawKeyPattern, jsonRawValueEnd)
	text = redactKeyedValues(text, equalsKeyPattern, equalsValueEnd)
	return redactKeyedValues(text, colonKeyPattern, colonValueEnd)
}

type valueEndFunc func(text string, start int, quote byte) int

func redactKeyedValues(text string, keyed *regexp.Regexp, valueEnd valueEndFunc) string {
	var b strings.Builder
	last := 0
	for _, m := range keyed.FindAllStringSubmatchIndex(text, -1) {
		key := text[m[2]:m[3]]
		if m[0] < last || !isSensitiveKey(key) {
			continue
		}
		start := m[1]
		if isAuthorizationKey(key) {
			start = skipAuthorizationScheme(text, start)
		}
		end := valueEnd(text, start, quoteOf(text, m))
		if end == start {
			continue
		}
		b.WriteString(text[last:start])
		b.WriteString(RedactedMarker)
		last = end
	}
	b.WriteString(text[last:])
	return b.String()
}

func quoteOf(text string, m []int) byte {
	if m[4] == m[5] {
		return 0
	}
	return text[m[4]]
}

func quotedValueEnd(text string, start int, quote byte) int {
	for i := start; i < len(text); i++ {
		switch text[i] {
		case escapeChar:
			i++
		case quote:
			return i
		case '\r', '\n':
			return i
		}
	}
	return len(text)
}

func equalsValueEnd(text string, start int, quote byte) int {
	if quote != 0 {
		return quotedValueEnd(text, start, quote)
	}
	end := start
	for end < len(text) && !strings.ContainsRune(equalsValueStops, rune(text[end])) {
		end++
	}
	return end
}

func colonValueEnd(text string, start int, quote byte) int {
	if quote != 0 {
		return quotedValueEnd(text, start, quote)
	}
	lineEnd := strings.IndexAny(text[start:], lineBreaks)
	if lineEnd < 0 {
		return len(text)
	}
	return start + lineEnd
}

func skipAuthorizationScheme(text string, start int) int {
	rest := text[start:]
	for _, scheme := range authorizationSchemes {
		if !hasSchemePrefix(rest, scheme) {
			continue
		}
		next := len(scheme)
		for next < len(rest) && (rest[next] == ' ' || rest[next] == '\t') {
			next++
		}
		return start + next
	}
	return start
}

func hasSchemePrefix(rest, scheme string) bool {
	if len(rest) <= len(scheme) || !strings.EqualFold(rest[:len(scheme)], scheme) {
		return false
	}
	return rest[len(scheme)] == ' ' || rest[len(scheme)] == '\t'
}

func isAuthorizationKey(key string) bool {
	return strings.Contains(keySeparators.Replace(strings.ToLower(key)), "authorization")
}

func isSensitiveKey(key string) bool {
	normalized := keySeparators.Replace(strings.ToLower(key))
	if slices.ContainsFunc(sensitiveFragments, func(fragment string) bool {
		return strings.Contains(normalized, fragment)
	}) {
		return true
	}
	return slices.ContainsFunc(keySegments(key), func(segment string) bool {
		return slices.Contains(sensitiveSegments, segment)
	})
}

func keySegments(key string) []string {
	var segments []string
	var word strings.Builder
	flush := func() {
		if word.Len() > 0 {
			segments = append(segments, word.String())
			word.Reset()
		}
	}
	var prev rune
	for _, r := range key {
		switch {
		case isKeySeparator(r):
			flush()
		case unicode.IsUpper(r) && unicode.IsLower(prev):
			flush()
			word.WriteRune(unicode.ToLower(r))
		default:
			word.WriteRune(unicode.ToLower(r))
		}
		prev = r
	}
	flush()
	return segments
}

func isKeySeparator(r rune) bool {
	return strings.ContainsRune("_-.[]", r)
}

func jsonRawValueEnd(text string, start int, _ byte) int {
	if start >= len(text) || text[start] == '"' {
		return start
	}
	if text[start] == '[' || text[start] == '{' {
		return balancedEnd(text, start)
	}
	end := start
	for end < len(text) && !strings.ContainsRune(jsonScalarStops, rune(text[end])) {
		end++
	}
	return end
}

func balancedEnd(text string, start int) int {
	depth, inString := 0, false
	for i := start; i < len(text); i++ {
		switch c := text[i]; {
		case inString && c == escapeChar:
			i++
		case c == '"':
			inString = !inString
		case inString:
		case c == '[' || c == '{':
			depth++
		case c == ']' || c == '}':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return len(text)
}

package domain

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/dinhson22121/qworkflows/internal/shared/sensitive"
)

const RedactedMarker = "[REDACTED]"

const (
	literalLookBehind = 256
	literalStops      = ",;)]}"
)

const (
	equalsValueStops = " \t\r\n&"
	lineBreaks       = "\r\n"
	escapeChar       = '\\'
	quoteChars       = "\"'\x60"
)

var authorizationSchemes = []string{"basic", "digest", "bearer", "negotiate", "ntlm", "token", "oauth", "hawk"}

type rule struct {
	pattern     *regexp.Regexp
	replacement string
}

var tokenRules = []rule{
	{regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----.*?(?:-----END [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----|\z)`), RedactedMarker},
	{regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{16,}`), RedactedMarker},
	{regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{20,}`), RedactedMarker},
	{regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{20,}`), RedactedMarker},
	{regexp.MustCompile(`\bxox[abprs]-[A-Za-z0-9-]{10,}`), RedactedMarker},
	{regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{30,}`), RedactedMarker},
	{regexp.MustCompile(`\beyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`), RedactedMarker},
	{regexp.MustCompile(`((?i:\bBearer)[ \t]+)[A-Za-z0-9._~+/=-]{8,}`), "${1}" + RedactedMarker},
}

const jsonScalarStops = ",}] \t\r\n"

const (
	keyPattern       = `([A-Za-z0-9_.\[\]-]+)`
	jsonSeparator    = `[ \t]*:[ \t]*(?:\r?\n[ \t]*)?`
	urlPasswordStart = `(://[^/\s:@]*:)`
)

var (
	jsonKeyPattern         = regexp.MustCompile(`"` + keyPattern + `"` + jsonSeparator + `(")`)
	jsonRawKeyPattern      = regexp.MustCompile(`"` + keyPattern + `"` + jsonSeparator + `()`)
	escapedJSONKeyPattern  = regexp.MustCompile(`\\"` + keyPattern + `\\"[ \t]*:[ \t]*(\\")`)
	singleQuotedKeyPattern = regexp.MustCompile(`'` + keyPattern + `'[ \t]*:[ \t]*([` + quoteChars + `]?)`)
	equalsKeyPattern       = regexp.MustCompile(keyPattern + `[ \t]*=[ \t]*([` + quoteChars + `]?)`)
	colonKeyPattern        = regexp.MustCompile(keyPattern + `[ \t]*:[ \t]*([` + quoteChars + `]?)`)
	blockScalarPattern     = regexp.MustCompile(`(?m)^([ \t]*(?:-[ \t]+)?)` + keyPattern + `([ \t]*:[ \t]*)[|>][-+0-9]*[ \t\r]*$`)
	urlPasswordPattern     = regexp.MustCompile(urlPasswordStart + `[^/?#\s"'\x60,;<>]+(@)`)
	optionPattern          = regexp.MustCompile(`--` + keyPattern + `[ \t]+([` + quoteChars + `]?)`)
)

type keyedPass struct {
	pattern  *regexp.Regexp
	valueEnd valueEndFunc
	needs    string
}

func argValueEnd(text string, start int, quote byte) int {
	if quote == escapeChar {
		return escapedValueEnd(text, start, quote)
	}
	if quote != 0 {
		return quotedValueEnd(text, start, quote)
	}
	if start < len(text) && text[start] == '-' {
		return start
	}
	end := start
	for end < len(text) && !strings.ContainsRune(" \t\r\n", rune(text[end])) {
		end++
	}
	return end
}

var keyedPasses = []keyedPass{
	{jsonKeyPattern, quotedValueEnd, ""},
	{jsonRawKeyPattern, jsonRawValueEnd, ""},
	{escapedJSONKeyPattern, escapedValueEnd, `\"`},
	{singleQuotedKeyPattern, colonValueEnd, "'"},
	{optionPattern, argValueEnd, "--"},
	{equalsKeyPattern, equalsValueEnd, ""},
	{colonKeyPattern, colonValueEnd, ""},
}

const (
	cliLineJoin = `\\\r?\n`
	cliWindow   = `(?:` + cliLineJoin + `|[^\n]){0,300}?`
	cliSep      = `(?:[ \t]|` + cliLineJoin + `)+`
	cliQuote    = `(\\"|[` + quoteChars + `]?)`
)

var cliPasses = []keyedPass{
	{regexp.MustCompile(`\bcurl\b` + cliWindow + `[ \t](?:-[A-Za-z]*u|--user)(?:` + cliSep + `|=)?` + cliQuote + `[^\s:/\\` + quoteChars + `]*:`), argValueEnd, "curl"},
	{regexp.MustCompile(`\b(?:docker|podman|helm|az|skopeo)\b(?:[ \t]+[A-Za-z][A-Za-z0-9-]*){0,2}?[ \t]+login\b` + cliWindow + `[ \t](?:-p|--password)(?:` + cliSep + `|=)?` + cliQuote), argValueEnd, "login"},
	{regexp.MustCompile(`\bredis-cli\b` + cliWindow + `[ \t](?:-a|--pass)(?:` + cliSep + `|=)?` + cliQuote), argValueEnd, "redis-cli"},
	{regexp.MustCompile(`\bsshpass\b` + cliWindow + `[ \t]-p(?:` + cliSep + `)?` + cliQuote), argValueEnd, "sshpass"},
	{regexp.MustCompile(`\b(?:mysql|mysqldump|mysqladmin)\b` + cliWindow + `[ \t]-p` + cliQuote), argValueEnd, "mysql"},
}

var (
	prefixedTokenPattern = regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}|\b(?:sk|rk)_(?:live|test)_[A-Za-z0-9]{16,}|\bwhsec_[A-Za-z0-9]{16,}|\bglpat-[A-Za-z0-9_-]{20,}|\bnpm_[A-Za-z0-9]{30,}|\bpypi-[A-Za-z0-9_-]{16,}|\bhf_[A-Za-z0-9]{20,}|\bya29\.[A-Za-z0-9_-]{20,}|\bSG\.[A-Za-z0-9_-]{16,}\.[A-Za-z0-9_-]{16,}|\bdop_v1_[a-f0-9]{32,}|\bbot\d{5,}:[A-Za-z0-9_-]{30,}`)
	prefixedTokenHints   = []string{"AKIA", "ASIA", "_live_", "_test_", "whsec_", "glpat-", "npm_", "pypi-", "hf_", "ya29.", "SG.", "dop_v1_", "bot"}
)

func applyTokenRules(text string) string {
	for _, rule := range tokenRules {
		text = rule.pattern.ReplaceAllString(text, rule.replacement)
	}
	if containsAny(text, prefixedTokenHints) {
		text = prefixedTokenPattern.ReplaceAllString(text, RedactedMarker)
	}
	return text
}

func containsAny(text string, needles []string) bool {
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}

func Redact(text string) string {
	text = applyTokenRules(text)
	text = redactURLPasswords(text)
	text = redactCLISecrets(text)
	text = redactBlockScalars(text)
	for _, pass := range keyedPasses {
		if pass.needs != "" && !strings.Contains(text, pass.needs) {
			continue
		}
		text = redactKeyedValues(text, pass.pattern, pass.valueEnd)
	}
	return text
}

func redactURLPasswords(text string) string {
	if !strings.Contains(text, "://") {
		return text
	}
	return urlPasswordPattern.ReplaceAllString(text, "${1}"+RedactedMarker+"${2}")
}

func redactCLISecrets(text string) string {
	for _, pass := range cliPasses {
		if strings.Contains(text, pass.needs) {
			text = redactArgValues(text, pass.pattern, pass.valueEnd)
		}
	}
	return text
}

func redactArgValues(text string, pattern *regexp.Regexp, valueEnd valueEndFunc) string {
	var b strings.Builder
	last := 0
	for _, m := range pattern.FindAllStringSubmatchIndex(text, -1) {
		if m[0] < last {
			continue
		}
		start := m[1]
		end := valueEnd(text, start, quoteOf(text, m[2:4]))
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

func redactBlockScalars(text string) string {
	if !strings.ContainsAny(text, "|>") {
		return text
	}
	var b strings.Builder
	last := 0
	for _, m := range blockScalarPattern.FindAllStringSubmatchIndex(text, -1) {
		if m[0] < last || !sensitive.IsKey(text[m[4]:m[5]]) {
			continue
		}
		end := blockBodyEnd(text, m[1], m[3]-m[2])
		if sensitive.IsWeakKey(text[m[4]:m[5]]) && !weakValueIsSecret(strings.TrimSpace(text[m[1]:end]), false) {
			continue
		}
		b.WriteString(text[last:m[7]])
		b.WriteString(RedactedMarker)
		last = end
	}
	b.WriteString(text[last:])
	return b.String()
}

func blockBodyEnd(text string, headerEnd, keyColumn int) int {
	end := headerEnd
	for pos := headerEnd; pos < len(text); {
		lineStart := pos + 1
		lineEnd := lineStart + lineLength(text[lineStart:])
		line := text[lineStart:lineEnd]
		content := strings.TrimLeft(line, " \t\r")
		if content != "" && len(line)-len(content) <= keyColumn {
			break
		}
		if content != "" {
			end = lineEnd
		}
		pos = lineEnd
	}
	return end
}

func lineLength(text string) int {
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		return i
	}
	return len(text)
}

type valueEndFunc func(text string, start int, quote byte) int

func redactKeyedValues(text string, keyed *regexp.Regexp, valueEnd valueEndFunc) string {
	var b strings.Builder
	last := 0
	for _, m := range keyed.FindAllStringSubmatchIndex(text, -1) {
		key := text[m[2]:m[3]]
		if m[0] < last || !sensitive.IsKey(key) {
			continue
		}
		start := m[1]
		if sensitive.IsAuthorizationKey(key) {
			start = skipAuthorizationScheme(text, start)
		}
		quote := quoteOf(text, m[4:6])
		end := valueEnd(text, start, quote)
		if quote == 0 && m[0] > 0 && isQuoteByte(text[m[0]-1]) {
			end = closingQuoteFrom(text, start, end, text[m[0]-1])
		}
		if end == start || (quote == 0 && isNonSecretLiteral(key, text[start:end])) || (sensitive.IsWeakKey(key) && !weakValueIsSecret(text[start:end], quote != 0)) {
			continue
		}
		b.WriteString(text[last:start])
		b.WriteString(RedactedMarker)
		last = end
	}
	b.WriteString(text[last:])
	return b.String()
}

func isQuoteByte(c byte) bool {
	return c == '"' || c == '\'' || c == '`'
}

func closingQuoteFrom(text string, start, end int, quote byte) int {
	if i := strings.IndexByte(text[start:end], quote); i >= 0 {
		return start + i
	}
	return end
}

var schemaWords = []string{"string", "str", "bool", "boolean", "int", "number", "null", "nil", "none", "undefined", "required", "optional", "true", "false"}

func isNonSecretLiteral(key, value string) bool {
	whole := strings.TrimRight(strings.TrimSpace(value), ",;")
	return slices.Contains(schemaWords, whole) || (isProseExemptKey(key) && isPlainProse(value)) || isCodeCall(key, value)
}

var (
	callExpressionPattern = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$.]*\(`)
	quotedArgPattern      = regexp.MustCompile(`'([^']*)'|"([^"]*)"`)
)

func isCodeCall(key, value string) bool {
	if !callExpressionPattern.MatchString(value) {
		return false
	}
	for _, m := range quotedArgPattern.FindAllStringSubmatch(value, -1) {
		if arg := m[1] + m[2]; sensitive.LooksLikeSecret(arg) || (arg != "" && sensitive.IsStrongKey(key)) {
			return false
		}
	}
	return true
}

func isProseExemptKey(key string) bool {
	normalized := strings.ToLower(strings.NewReplacer("_", "", "-", "", ".", "").Replace(key))
	return strings.Contains(normalized, "token") || strings.Contains(normalized, "credential")
}

func isPlainProse(value string) bool {
	words := strings.Fields(value)
	return len(words) >= 2 && isLowercaseWord(words[0]) && isLowercaseWord(words[1])
}

func isLowercaseWord(word string) bool {
	for _, r := range word {
		if !unicode.IsLower(r) {
			return false
		}
	}
	return word != ""
}

func weakValueIsSecret(value string, quoted bool) bool {
	if quoted {
		return sensitive.LooksLikeSecret(value)
	}
	return sensitive.LooksLikeSecret(firstWord(value))
}

func firstWord(value string) string {
	if i := strings.IndexAny(value, " \t\r\n,;)]}"); i >= 0 {
		return value[:i]
	}
	return value
}

func quoteOf(text string, group []int) byte {
	if group[0] == group[1] {
		return 0
	}
	return text[group[0]]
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

func escapedValueEnd(text string, start int, _ byte) int {
	closing := strings.Index(text[start:], `\"`)
	if closing < 0 {
		closing = len(text) - start
	}
	if lineBreak := strings.IndexByte(text[start:start+closing], '\n'); lineBreak >= 0 {
		return start + lineBreak
	}
	return start + closing
}

func equalsValueEnd(text string, start int, quote byte) int {
	if quote == 0 && start < len(text) && strings.ContainsRune("=~>", rune(text[start])) {
		return start
	}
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
	if strings.HasPrefix(text[start:], "=") || strings.HasPrefix(text[start:], ":") {
		return start
	}
	lineEnd := strings.IndexAny(text[start:], lineBreaks)
	if lineEnd < 0 {
		lineEnd = len(text) - start
	}
	if insideLiteral(text, start) {
		if stop := strings.IndexAny(text[start:start+lineEnd], literalStops); stop >= 0 {
			return start + stop
		}
	}
	return start + lineEnd
}

func insideLiteral(text string, start int) bool {
	depth := 0
	for i := start - 1; i >= 0 && i >= start-literalLookBehind; i-- {
		switch text[i] {
		case '\n', '\r':
			return false
		case ')', ']', '}':
			depth++
		case '(', '[', '{':
			if depth == 0 {
				return true
			}
			depth--
		}
	}
	return false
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

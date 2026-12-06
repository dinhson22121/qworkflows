package domain

import "regexp"

const RedactedMarker = "[REDACTED]"

const sensitiveKeys = `token|access_token|refresh_token|api_key|apikey|api-key|secret|client_secret|password|passwd|authorization|private_key`

type redaction struct {
	pattern     *regexp.Regexp
	replacement string
}

var redactions = []redaction{
	{regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?-----END [A-Z0-9 ]*PRIVATE KEY-----`), RedactedMarker},
	{regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{16,}`), RedactedMarker},
	{regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{20,}`), RedactedMarker},
	{regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{20,}`), RedactedMarker},
	{regexp.MustCompile(`\bxox[abprs]-[A-Za-z0-9-]{10,}`), RedactedMarker},
	{regexp.MustCompile(`\bAKIA[0-9A-Z]{16}`), RedactedMarker},
	{regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{30,}`), RedactedMarker},
	{regexp.MustCompile(`\beyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`), RedactedMarker},
	{regexp.MustCompile(`(\bBearer[ \t]+)[A-Za-z0-9._~+/=-]{8,}`), "${1}" + RedactedMarker},
	{regexp.MustCompile(`(?i)("(?:` + sensitiveKeys + `)"[ \t]*:[ \t]*")[^"]+(")`), "${1}" + RedactedMarker + "${2}"},
	{regexp.MustCompile(`(?i)\b(` + sensitiveKeys + `)([ \t]*[=:][ \t]*["']?)[^\s"'&,]+`), "${1}${2}" + RedactedMarker},
}

func Redact(text string) string {
	for _, rule := range redactions {
		text = rule.pattern.ReplaceAllString(text, rule.replacement)
	}
	return text
}

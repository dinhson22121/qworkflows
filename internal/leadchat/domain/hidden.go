package domain

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

const (
	hiddenControlFormat = `\x%02x`
	hiddenBMPFormat     = `\u%04X`
	hiddenWideFormat    = `\u{%X}`
	maxBMPRune          = 0xFFFF
)

func isHiddenRune(r rune) bool {
	if r == '\n' || r == '\t' {
		return false
	}
	return unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
}

func hasHiddenChars(text string) bool {
	return strings.IndexFunc(text, isHiddenRune) >= 0
}

func containsHiddenChars(value any) bool {
	switch typed := value.(type) {
	case string:
		return hasHiddenChars(typed)
	case map[string]any:
		for _, item := range typed {
			if containsHiddenChars(item) {
				return true
			}
		}
		return false
	case []any:
		return slices.ContainsFunc(typed, containsHiddenChars)
	default:
		return false
	}
}

func escapeHiddenChars(text string) string {
	if !hasHiddenChars(text) {
		return text
	}
	var b strings.Builder
	b.Grow(len(text))
	for _, r := range text {
		if isHiddenRune(r) {
			b.WriteString(escapeHiddenRune(r))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func escapeHiddenRune(r rune) string {
	switch {
	case unicode.IsControl(r):
		return fmt.Sprintf(hiddenControlFormat, r)
	case r <= maxBMPRune:
		return fmt.Sprintf(hiddenBMPFormat, r)
	default:
		return fmt.Sprintf(hiddenWideFormat, r)
	}
}

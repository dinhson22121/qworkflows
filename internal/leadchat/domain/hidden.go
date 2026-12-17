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

var hiddenRuneSet = map[rune]struct{}{
	0x034F: {}, 0x115F: {}, 0x1160: {}, 0x180E: {}, 0x2800: {}, 0x3164: {}, 0xFFA0: {},
}

var hiddenRuneRanges = &unicode.RangeTable{
	R16: []unicode.Range16{{Lo: 0xFE00, Hi: 0xFE0F, Stride: 1}},
	R32: []unicode.Range32{{Lo: 0xE0100, Hi: 0xE01EF, Stride: 1}},
}

func isHiddenRune(r rune) bool {
	if r == '\n' || r == '\t' {
		return false
	}
	if _, listed := hiddenRuneSet[r]; listed {
		return true
	}
	return unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp, hiddenRuneRanges)
}

func hasHiddenChars(text string) bool {
	return strings.IndexFunc(text, isHiddenRune) >= 0
}

func containsHiddenChars(value any) bool {
	switch typed := value.(type) {
	case string:
		return hasHiddenChars(typed)
	case map[string]any:
		for key, item := range typed {
			if hasHiddenChars(key) || containsHiddenChars(item) {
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

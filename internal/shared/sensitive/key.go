package sensitive

import (
	"slices"
	"strings"
	"unicode"
)

var keyFragments = []string{
	"token", "secret", "password", "passphrase", "passwd", "apikey", "accesskey", "privatekey",
	"credential", "session", "cookie", "authorization",
}

var wholeSegments = []string{"auth", "oauth", "pass", "pwd", "pw", "key", "bearer"}

var keySeparators = strings.NewReplacer("_", "", "-", "")

func IsAuthorizationKey(key string) bool {
	return strings.Contains(keySeparators.Replace(strings.ToLower(key)), "authorization")
}

func IsKey(key string) bool {
	normalized := keySeparators.Replace(strings.ToLower(key))
	if slices.ContainsFunc(keyFragments, func(fragment string) bool {
		return strings.Contains(normalized, fragment)
	}) {
		return true
	}
	return slices.ContainsFunc(keySegments(key), func(segment string) bool {
		return slices.Contains(wholeSegments, segment)
	})
}

func IsWeakKey(key string) bool {
	if !IsKey(key) {
		return false
	}
	normalized := keySeparators.Replace(strings.ToLower(key))
	rest := strings.ReplaceAll(normalized, "tokens", "")
	segments := keySegments(key)
	if strongKeyMatch(rest, segments) {
		return false
	}
	return strings.Contains(normalized, "tokens") || slices.ContainsFunc(segments, isWeakSegment)
}

func strongKeyMatch(normalized string, segments []string) bool {
	if strings.Contains(normalized, "token") || slices.ContainsFunc(keyFragments, func(fragment string) bool {
		return fragment != "token" && strings.Contains(normalized, fragment)
	}) {
		return true
	}
	return slices.ContainsFunc(segments, func(segment string) bool {
		return slices.Contains(wholeSegments, segment) && !isWeakSegment(segment)
	})
}

func isWeakSegment(segment string) bool {
	return segment == "pass" || segment == "auth"
}

func keySegments(key string) []string {
	runes := []rune(key)
	var segments []string
	var word strings.Builder
	flush := func() {
		if word.Len() > 0 {
			segments = append(segments, word.String())
			word.Reset()
		}
	}
	for i, r := range runes {
		switch {
		case isKeySeparator(r):
			flush()
		case unicode.IsUpper(r) && startsWord(runes, i):
			flush()
			word.WriteRune(unicode.ToLower(r))
		default:
			word.WriteRune(unicode.ToLower(r))
		}
	}
	flush()
	return segments
}

func startsWord(runes []rune, i int) bool {
	if i == 0 {
		return false
	}
	if unicode.IsLower(runes[i-1]) {
		return true
	}
	return unicode.IsUpper(runes[i-1]) && i+1 < len(runes) && unicode.IsLower(runes[i+1])
}

func isKeySeparator(r rune) bool {
	return unicode.IsDigit(r) || strings.ContainsRune("_-.[]", r)
}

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
	return unicode.IsDigit(r) || strings.ContainsRune("_-.[]", r)
}

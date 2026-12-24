package sensitive

import (
	"slices"
	"strings"
	"unicode"
)

var strongFragments = []string{
	"secret", "password", "passphrase", "passwd", "apikey", "accesskey", "privatekey",
	"credential", "authorization", "connectionstring",
}

var keyFragments = append([]string{"session", "cookie"}, strongFragments...)

var wholeSegments = []string{"auth", "oauth", "pass", "pwd", "pw", "key", "bearer"}

var strongSegments = []string{"pwd", "pw", "bearer"}

var nonSecretSuffixes = []string{"count", "name", "id", "type", "length", "len", "url"}

var compoundCredentialWords = []string{"pass", "pwd", "pw", "auth"}

var compoundKeyPrefixes = []string{
	"ssh", "api", "access", "private", "secret", "tls", "ssl", "jwt", "encryption", "signing",
	"master", "service", "account", "client", "storage", "deploy", "license",
}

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
	segments := keySegments(key)
	if namesWord(segments, normalized, "token") || namesWord(segments, normalized, "tokens") {
		return true
	}
	return slices.ContainsFunc(segments, func(segment string) bool {
		return slices.Contains(wholeSegments, segment)
	})
}

func namesWord(segments []string, normalized, word string) bool {
	return slices.Contains(segments, word) || strings.HasSuffix(normalized, word)
}

func IsStrongKey(key string) bool {
	segments := keySegments(key)
	if len(segments) > 0 && slices.Contains(nonSecretSuffixes, segments[len(segments)-1]) {
		return false
	}
	normalized := keySeparators.Replace(strings.ToLower(key))
	if namesWord(segments, normalized, "token") {
		return true
	}
	if slices.ContainsFunc(strongFragments, func(fragment string) bool {
		return strings.Contains(normalized, fragment)
	}) {
		return true
	}
	if slices.ContainsFunc(segments, func(segment string) bool {
		return slices.Contains(strongSegments, segment)
	}) {
		return true
	}
	return hasCompoundCredential(segments)
}

func hasCompoundCredential(segments []string) bool {
	for i := 1; i < len(segments); i++ {
		if slices.Contains(compoundCredentialWords, segments[i]) {
			return true
		}
		if segments[i] == "key" && slices.Contains(compoundKeyPrefixes, segments[i-1]) {
			return true
		}
	}
	return false
}

func IsWeakKey(key string) bool {
	return IsKey(key) && !IsStrongKey(key)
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

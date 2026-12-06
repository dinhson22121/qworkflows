package domain

import "strings"

const gitDirName = ".git"

var (
	secretExactNames   = toSet(".netrc", ".npmrc", ".aws", ".ssh", "data")
	secretNamePrefixes = []string{".env", "id_"}
	secretSuffixes     = []string{".pem", ".key", ".p12", ".pfx"}
	secretKeywords     = []string{"secret", "credential", "token"}
)

func isSecretPath(rel string) bool {
	for _, segment := range segments(rel) {
		if isSecretSegment(strings.ToLower(segment)) {
			return true
		}
	}
	return false
}

func isSecretSegment(segment string) bool {
	return secretExactNames[segment] || hasAnyPrefix(segment, secretNamePrefixes) ||
		hasAnySuffix(segment, secretSuffixes) || containsAny(segment, secretKeywords)
}

func hasAnyPrefix(text string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(text, prefix) {
			return true
		}
	}
	return false
}

func hasAnySuffix(text string, suffixes []string) bool {
	for _, suffix := range suffixes {
		if strings.HasSuffix(text, suffix) {
			return true
		}
	}
	return false
}

func containsAny(text string, needles []string) bool {
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}

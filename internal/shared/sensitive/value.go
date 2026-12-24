package sensitive

import (
	"regexp"
	"strings"
	"unicode"
)

const minSecretLength = 16

var (
	snakeIdentifier = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*(?:[_-][A-Za-z0-9]+)+$`)
	camelIdentifier = regexp.MustCompile(`^[a-z][a-z0-9]*(?:[A-Z][a-z0-9]*)+[0-9]*$`)
	dottedSegment   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

func LooksLikeSecret(value string) bool {
	if len(value) < minSecretLength || strings.ContainsFunc(value, unicode.IsSpace) {
		return false
	}
	if isPathOrURL(value) || isDottedCode(value) || isIdentifier(value) {
		return false
	}
	return mixesLettersAndDigits(value)
}

func isPathOrURL(value string) bool {
	return strings.Contains(value, "://") || strings.ContainsAny(value, `\`) ||
		strings.HasPrefix(value, "/") || strings.HasPrefix(value, "~") || strings.HasPrefix(value, ".") ||
		strings.Count(value, "/") >= 2
}

func isDottedCode(value string) bool {
	parts := strings.Split(value, ".")
	if len(parts) < 2 {
		return false
	}
	for _, part := range parts {
		if !dottedSegment.MatchString(part) {
			return false
		}
	}
	return true
}

func isIdentifier(value string) bool {
	if strings.Contains(value, "_") || strings.Contains(value, "-") {
		return snakeIdentifier.MatchString(value) && everySegmentShort(value)
	}
	return camelIdentifier.MatchString(value)
}

func everySegmentShort(value string) bool {
	for _, segment := range strings.FieldsFunc(value, func(r rune) bool { return r == '_' || r == '-' }) {
		if len(segment) > 12 {
			return false
		}
	}
	return true
}

func mixesLettersAndDigits(value string) bool {
	hasLetter, hasDigit := false, false
	for _, r := range value {
		hasLetter = hasLetter || unicode.IsLetter(r)
		hasDigit = hasDigit || unicode.IsDigit(r)
	}
	return hasLetter && hasDigit
}

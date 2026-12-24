package sensitive

import (
	"regexp"
	"strings"
	"unicode"
)

const (
	minSecretLength           = 16
	minHexTokenLength         = 24
	minWordLength             = 3
	minPlainWordLength        = 3
	maxShortWords             = 1
	maxUnseparatedDigitPieces = 1
	maxConsonantRun           = 4
	maxSeparatedOddPieces     = 2
	maxAcronyms               = 1
	maxVersionSuffixes        = 1
	vowels                    = "aeiouAEIOU"
)

var (
	uuidShape        = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	wordHexID        = regexp.MustCompile(`^[A-Za-z]{2,}[-_][0-9a-fA-F]{8,}$`)
	dotted           = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	lowerPathSegment = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
	hexOnly          = regexp.MustCompile(`^[0-9a-fA-F]+$`)
)

func LooksLikeSecret(value string) bool {
	if len(value) < minSecretLength || strings.ContainsFunc(value, unicode.IsSpace) {
		return false
	}
	if isPathOrURL(value) || isDottedCode(value) || isIdentifierShape(value) {
		return false
	}
	return mixesLettersAndDigits(value)
}

func isPathOrURL(value string) bool {
	if strings.Contains(value, "://") || strings.ContainsRune(value, '\\') {
		return true
	}
	if strings.HasPrefix(value, "~") || strings.HasPrefix(value, ".") {
		return true
	}
	segments := strings.Split(strings.TrimPrefix(value, "/"), "/")
	if strings.Count(value, "/") < 2 && !strings.HasPrefix(value, "/") {
		return false
	}
	for _, segment := range segments {
		if !isPathSegment(segment) {
			return false
		}
	}
	return true
}

func isPathSegment(segment string) bool {
	if len(segment) < minWordLength {
		return false
	}
	if name, ext, found := strings.Cut(segment, "."); found && ext != "" && dotted.MatchString(name) {
		return true
	}
	return lowerPathSegment.MatchString(segment) || isWordIdentifier(segment)
}

func isDottedCode(value string) bool {
	parts := strings.Split(value, ".")
	if len(parts) < 2 {
		return false
	}
	for _, part := range parts {
		if !dotted.MatchString(part) {
			return false
		}
	}
	return true
}

func isIdentifierShape(value string) bool {
	if len(value) >= minHexTokenLength && hexOnly.MatchString(value) {
		return false
	}
	return uuidShape.MatchString(value) || wordHexID.MatchString(value) || isWordIdentifier(value)
}

func isWordIdentifier(value string) bool {
	runes := []rune(value)
	for _, r := range runes {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '-' {
			return false
		}
	}
	pieces := wordPieces(runes)
	separated := strings.ContainsAny(value, "_-")
	letterPieces, oddPieces, acronyms, versions, shortWords, digitPieces := 0, 0, 0, 0, 0, 0
	for i, piece := range pieces {
		if isDigitRun(piece) {
			digitPieces++
			continue
		}
		letterPieces++
		switch {
		case isPlainWord(piece):
		case separated && (isAllUpper(piece) || isVersionSuffix(piece)):
		case isVersionSuffix(piece) && i+1 < len(pieces) && isDigitRun(pieces[i+1]) && versions < maxVersionSuffixes:
			versions++
		case !separated && i == 0 && isVersionSuffix(piece) && i+1 < len(pieces) && startsUpper(pieces[i+1]) && versions < maxVersionSuffixes:
			versions++
		case isAcronym(piece) && acronyms < maxAcronyms:
			acronyms++
		case !separated && isShortWord(piece) && shortWords < maxShortWords:
			shortWords++
		default:
			oddPieces++
		}
	}
	if !separated && digitPieces > maxUnseparatedDigitPieces {
		return false
	}
	return letterPieces > 0 && oddPieces <= maxOddPieces(separated)
}

func maxOddPieces(separated bool) int {
	if separated {
		return maxSeparatedOddPieces
	}
	return 0
}

func isAcronym(piece string) bool {
	return len(piece) >= 2 && len(piece) <= 4 && isAllUpper(piece)
}

func isPlainWord(piece string) bool {
	if len(piece) < minPlainWordLength || isAllUpper(piece) || !strings.ContainsAny(piece, vowels) {
		return false
	}
	runes := []rune(piece)
	if unicode.IsUpper(runes[0]) {
		runes = runes[1:]
	}
	consonants := 0
	for _, r := range runes {
		if !unicode.IsLower(r) {
			return false
		}
		if strings.ContainsRune(vowels, r) {
			consonants = 0
			continue
		}
		consonants++
		if consonants > maxConsonantRun {
			return false
		}
	}
	return true
}

func isShortWord(piece string) bool {
	if len(piece) != 2 || isAllUpper(piece) || !strings.ContainsAny(piece, vowels) {
		return false
	}
	for _, r := range piece[1:] {
		if !unicode.IsLower(r) {
			return false
		}
	}
	return unicode.IsLetter(rune(piece[0]))
}

func startsUpper(piece string) bool {
	return unicode.IsUpper([]rune(piece)[0])
}

func isAllUpper(piece string) bool {
	for _, r := range piece {
		if !unicode.IsUpper(r) {
			return false
		}
	}
	return true
}

func isVersionSuffix(piece string) bool {
	return len(piece) == 1 && piece[0] >= 'a' && piece[0] <= 'z'
}

func wordPieces(runes []rune) []string {
	var pieces []string
	var current []rune
	flush := func() {
		if len(current) > 0 {
			pieces = append(pieces, string(current))
			current = nil
		}
	}
	for i, r := range runes {
		if r == '_' || r == '-' {
			flush()
			continue
		}
		if i > 0 && startsPiece(runes, i) {
			flush()
		}
		current = append(current, r)
	}
	flush()
	return pieces
}

func startsPiece(runes []rune, i int) bool {
	prev, cur := runes[i-1], runes[i]
	switch {
	case unicode.IsLower(prev) && unicode.IsUpper(cur):
		return true
	case unicode.IsLetter(prev) != unicode.IsLetter(cur):
		return true
	case unicode.IsUpper(prev) && unicode.IsUpper(cur) && i+1 < len(runes) && unicode.IsLower(runes[i+1]):
		return true
	}
	return false
}

func isDigitRun(piece string) bool {
	for _, r := range piece {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return piece != ""
}

func mixesLettersAndDigits(value string) bool {
	hasLower, hasUpper, hasDigit := false, false, false
	for _, r := range value {
		hasLower = hasLower || unicode.IsLower(r)
		hasUpper = hasUpper || unicode.IsUpper(r)
		hasDigit = hasDigit || unicode.IsDigit(r)
	}
	return (hasLower && hasUpper) || (hasDigit && (hasLower || hasUpper))
}

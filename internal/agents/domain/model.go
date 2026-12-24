package domain

import (
	"slices"
	"strings"
	"unicode"
)

const (
	FamilyOpus   = "opus"
	FamilySonnet = "sonnet"
	FamilyHaiku  = "haiku"
	FamilyFable  = "fable"
	FamilyMythos = "mythos"
	FamilyGemini = "gemini"
	FamilyOther  = "other"

	modelPrefixClaude  = "claude"
	modelDateLength    = 8
	modelBracket       = "["
	modelWordSeparator = "-"
)

var knownFamilies = []string{FamilyOpus, FamilySonnet, FamilyHaiku, FamilyFable, FamilyMythos, FamilyGemini}

var claudeFamilies = []string{FamilyOpus, FamilySonnet, FamilyHaiku, FamilyFable, FamilyMythos}

var effortSuffixes = []string{"low", "medium", "high", "xhigh", "max"}

func ModelFamily(model string) string {
	lowered := strings.ToLower(model)
	for _, family := range knownFamilies {
		if strings.Contains(lowered, family) {
			return family
		}
	}
	return FamilyOther
}

func ModelDisplayName(model string) string {
	if name, ok := displayName(model); ok {
		return name
	}
	return model
}

func displayName(model string) (string, bool) {
	id, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(model)), modelBracket)
	words := dropTrailingNoise(strings.Split(id, modelWordSeparator))
	if len(words) > 0 && words[0] == modelPrefixClaude {
		words = words[1:]
	}
	if len(words) == 0 {
		return "", false
	}
	if words[0] == FamilyGemini {
		return geminiName(words[1:])
	}
	return claudeName(words)
}

func dropTrailingNoise(words []string) []string {
	for len(words) > 0 {
		last := words[len(words)-1]
		if !slices.Contains(effortSuffixes, last) && !isDate(last) {
			return words
		}
		words = words[:len(words)-1]
	}
	return words
}

func isDate(word string) bool {
	return len(word) == modelDateLength && allDigits(word)
}

func allDigits(word string) bool {
	return word != "" && !strings.ContainsFunc(word, func(r rune) bool { return r < '0' || r > '9' })
}

func claudeName(words []string) (string, bool) {
	idx := slices.IndexFunc(words, func(word string) bool { return slices.Contains(claudeFamilies, word) })
	if idx < 0 {
		return "", false
	}
	version := slices.Concat(words[:idx], words[idx+1:])
	for _, part := range version {
		if !allDigits(part) {
			return "", false
		}
	}
	name := titleWord(words[idx])
	if len(version) == 0 {
		return name, true
	}
	return name + " " + strings.Join(version, "."), true
}

func geminiName(words []string) (string, bool) {
	names := []string{titleWord(FamilyGemini)}
	for _, word := range words {
		if !isNamePart(word) {
			return "", false
		}
		names = append(names, titleWord(word))
	}
	return strings.Join(names, " "), true
}

func isNamePart(word string) bool {
	return word != "" && !strings.ContainsFunc(word, func(r rune) bool {
		return r > unicode.MaxASCII || (!unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '.')
	})
}

func titleWord(word string) string {
	return strings.ToUpper(word[:1]) + word[1:]
}

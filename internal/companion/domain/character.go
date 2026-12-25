package domain

import (
	"strings"
	"unicode"
)

const (
	MaxCharacterBytes = 100 << 20
	MaxCreditRunes    = 80
)

type Character struct {
	Name           string
	Authors        []string
	CreditRequired bool
}

func (c Character) Credit() string {
	if !c.CreditRequired {
		return ""
	}
	authors := make([]string, 0, len(c.Authors))
	for _, author := range c.Authors {
		if author = plainText(author); author != "" {
			authors = append(authors, author)
		}
	}
	parts := make([]string, 0, 2)
	for _, part := range []string{plainText(c.Name), strings.Join(authors, ", ")} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	return capRunes(strings.Join(parts, " · "), MaxCreditRunes)
}

func plainText(text string) string {
	visible := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, text)
	return strings.Join(strings.Fields(visible), " ")
}

func capRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit-1]) + "…"
}

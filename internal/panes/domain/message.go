package domain

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

const MaxMessageRunes = 8000

var (
	ErrEmptyText   = errors.New("message is empty")
	ErrTextTooLong = errors.New("message is too long")
)

func CleanMessage(text string) (string, error) {
	cleaned := strings.ReplaceAll(strings.TrimSpace(text), "\r\n", "\n")
	cleaned = StripControls(cleaned)
	cleaned = strings.TrimSpace(cleaned)
	switch {
	case cleaned == "":
		return "", ErrEmptyText
	case utf8.RuneCountInString(cleaned) > MaxMessageRunes:
		return "", ErrTextTooLong
	}
	return cleaned, nil
}

func StripControls(text string) string {
	return strings.Map(keepPrintable, text)
}

func keepPrintable(r rune) rune {
	if r == '\n' || r == '\t' {
		return r
	}
	if unicode.IsControl(r) {
		return -1
	}
	return r
}

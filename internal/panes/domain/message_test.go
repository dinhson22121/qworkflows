package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestCleanMessageKeepsTextAndDropsControls(t *testing.T) {
	cases := map[string]string{
		"  hello  ":              "hello",
		"line1\r\nline2":         "line1\nline2",
		"a\tb\nc":                "a\tb\nc",
		"\x1b[201~evil\x1b[200~": "[201~evil[200~",
		"bell\x07\x00x\x7f":      "bellx",
		"c1\u009bz":              "c1z",
		"\r\n  ok \r\n":          "ok",
		"héllo 🙂":                "héllo 🙂",
	}
	for raw, want := range cases {
		got, err := CleanMessage(raw)
		if err != nil || got != want {
			t.Errorf("CleanMessage(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
}

func TestCleanMessageRejectsEmptyAndTooLong(t *testing.T) {
	for _, raw := range []string{"", "   ", "\x1b\x07", "\r\n"} {
		if _, err := CleanMessage(raw); !errors.Is(err, ErrEmptyText) {
			t.Errorf("CleanMessage(%q) err = %v, want ErrEmptyText", raw, err)
		}
	}
	if _, err := CleanMessage(strings.Repeat("x", MaxMessageRunes)); err != nil {
		t.Errorf("exactly %d runes rejected: %v", MaxMessageRunes, err)
	}
	if _, err := CleanMessage(strings.Repeat("é", MaxMessageRunes+1)); !errors.Is(err, ErrTextTooLong) {
		t.Errorf("over limit err = %v, want ErrTextTooLong", err)
	}
}

package domain

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCharacterCredit(t *testing.T) {
	tests := []struct {
		name      string
		character Character
		want      string
	}{
		{name: "name and authors", character: Character{Name: "Momo", Authors: []string{"ann", "bo"}, CreditRequired: true}, want: "Momo · ann, bo"},
		{name: "not asked for", character: Character{Name: "Momo", Authors: []string{"ann"}}, want: ""},
		{name: "no name", character: Character{Authors: []string{" ann "}, CreditRequired: true}, want: "ann"},
		{name: "nothing to say", character: Character{CreditRequired: true}, want: ""},
		{name: "control and direction marks go", character: Character{Name: "Mo\u202emo\n\t x", Authors: []string{"\x00", "a\u200bnn"}, CreditRequired: true}, want: "Momo x · ann"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.character.Credit(); got != tt.want {
				t.Errorf("Credit() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCharacterCreditIsCapped(t *testing.T) {
	credit := Character{Name: strings.Repeat("é", 300), CreditRequired: true}.Credit()

	if utf8.RuneCountInString(credit) != MaxCreditRunes || !strings.HasSuffix(credit, "…") {
		t.Errorf("Credit() = %d runes %q", utf8.RuneCountInString(credit), credit)
	}
}

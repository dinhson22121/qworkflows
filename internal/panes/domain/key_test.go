package domain

import "testing"

func TestParseKeyAcceptsOnlyTheWhitelist(t *testing.T) {
	accepted := []string{"escape", "enter", "up", "down", "y", "n", "1", "5", "9"}
	for _, raw := range accepted {
		if _, ok := ParseKey(raw); !ok {
			t.Errorf("ParseKey(%q) rejected a whitelisted key", raw)
		}
	}
	rejected := []string{"", "0", "10", "tab", "a", "ctrl-c", "Escape", "enter ", "f1"}
	for _, raw := range rejected {
		if _, ok := ParseKey(raw); ok {
			t.Errorf("ParseKey(%q) accepted a key outside the whitelist", raw)
		}
	}
}

func TestEveryKeyButEscapeNeedsAQuestion(t *testing.T) {
	cases := map[Key]bool{
		KeyEscape: false, KeyEnter: true, KeyUp: true, KeyDown: true, KeyYes: true, KeyNo: true,
		"1": true, "9": true,
	}
	for key, want := range cases {
		if got := key.NeedsQuestion(); got != want {
			t.Errorf("%q.NeedsQuestion() = %v, want %v", key, got, want)
		}
	}
}

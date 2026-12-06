package domain

import (
	"encoding/json"
	"testing"
)

func TestTruncateRunesRespectsRuneBoundaries(t *testing.T) {
	tests := []struct {
		name  string
		input string
		limit int
		want  string
	}{
		{name: "shorter than limit", input: "abc", limit: 5, want: "abc"},
		{name: "exact limit", input: "abc", limit: 3, want: "abc"},
		{name: "ascii cut", input: "abcdef", limit: 2, want: "ab"},
		{name: "multibyte cut keeps whole runes", input: "héllo", limit: 2, want: "hé"},
		{name: "zero limit", input: "abc", limit: 0, want: ""},
		{name: "empty input", input: "", limit: 4, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := truncateRunes(tt.input, tt.limit); got != tt.want {
				t.Fatalf("truncateRunes(%q, %d) = %q, want %q", tt.input, tt.limit, got, tt.want)
			}
		})
	}
}

func TestSummarizeInputHandlesEmptyAndNonObjectInput(t *testing.T) {
	tests := []struct {
		name string
		raw  json.RawMessage
		want string
	}{
		{name: "nil raw input", raw: nil, want: ""},
		{name: "object with no known fields", raw: json.RawMessage(`{"other":"x"}`), want: `{"other":"x"}`},
		{name: "object with known field", raw: json.RawMessage(`{"query":"find me"}`), want: "find me"},
		{name: "invalid JSON falls back to raw text", raw: json.RawMessage(`{bad`), want: `{bad`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := summarizeInput(tt.raw); got != tt.want {
				t.Fatalf("summarizeInput() = %q, want %q", got, tt.want)
			}
		})
	}
}

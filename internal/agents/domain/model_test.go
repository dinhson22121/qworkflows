package domain

import "testing"

func TestModelFamilyMapsKnownFamiliesCaseInsensitively(t *testing.T) {
	tests := []struct {
		name  string
		model string
		want  string
	}{
		{name: "opus full id", model: "claude-opus-5-5", want: FamilyOpus},
		{name: "sonnet full id", model: "claude-sonnet-4-5-20250929", want: FamilySonnet},
		{name: "haiku full id", model: "claude-haiku-5-5", want: FamilyHaiku},
		{name: "fable full id", model: "claude-fable-5-2", want: FamilyFable},
		{name: "mythos full id", model: "claude-mythos-5-2", want: FamilyMythos},
		{name: "upper case family", model: "CLAUDE-OPUS-4", want: FamilyOpus},
		{name: "unknown model", model: "gpt-4o", want: FamilyOther},
		{name: "empty model", model: "", want: FamilyOther},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ModelFamily(tt.model); got != tt.want {
				t.Fatalf("ModelFamily(%q) = %q, want %q", tt.model, got, tt.want)
			}
		})
	}
}

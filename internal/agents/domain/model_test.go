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

func TestModelDisplayNameReadsExactModelIDs(t *testing.T) {
	tests := []struct {
		name  string
		model string
		want  string
	}{
		{name: "opus with minor version", model: "claude-opus-5-6", want: "Opus 5.6"},
		{name: "opus with major version only", model: "claude-opus-5", want: "Opus 5"},
		{name: "haiku drops date suffix", model: "claude-haiku-4-5-20251001", want: "Haiku 4.5"},
		{name: "old version order", model: "claude-3-5-sonnet-20241022", want: "Sonnet 3.5"},
		{name: "effort suffix dropped", model: "claude-sonnet-5-5-low", want: "Sonnet 5.5"},
		{name: "xhigh effort suffix dropped", model: "claude-opus-5-6-xhigh", want: "Opus 5.6"},
		{name: "context bracket dropped", model: "claude-sonnet-5-5[1m]", want: "Sonnet 5.5"},
		{name: "effort and bracket dropped", model: "claude-opus-5-6-max[1m]", want: "Opus 5.6"},
		{name: "upper case id", model: "CLAUDE-OPUS-5-6", want: "Opus 5.6"},
		{name: "gemini codename with effort", model: "gemini-4-neon-medium", want: "Gemini 4 Neon"},
		{name: "gemini codename low effort", model: "gemini-4-hydrogen-low", want: "Gemini 4 Hydrogen"},
		{name: "gemini dotted version", model: "gemini-2.5-pro", want: "Gemini 2.5 Pro"},
		{name: "family word only", model: "opus", want: "Opus"},
		{name: "family word with version", model: "sonnet-5-5-low", want: "Sonnet 5.5"},
		{name: "gemini family word only", model: "gemini", want: "Gemini"},
		{name: "claude prefix only stays unchanged", model: "claude", want: "claude"},
		{name: "unknown claude suffix stays unchanged", model: "claude-opus-4-6-thinking", want: "claude-opus-4-6-thinking"},
		{name: "unknown model stays unchanged", model: "gpt-4o", want: "gpt-4o"},
		{name: "gemini with odd characters stays unchanged", model: "gemini-4_neon", want: "gemini-4_neon"},
		{name: "gemini with non-ASCII letters stays unchanged", model: "gemini-4-néon", want: "gemini-4-néon"},
		{name: "claude with non-ASCII digits stays unchanged", model: "claude-opus-٥-٦", want: "claude-opus-٥-٦"},
		{name: "empty stays empty", model: "", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ModelDisplayName(tt.model); got != tt.want {
				t.Fatalf("ModelDisplayName(%q) = %q, want %q", tt.model, got, tt.want)
			}
		})
	}
}

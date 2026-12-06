package infrastructure

import (
	"reflect"
	"testing"
)

func TestScrubEnvRemovesSensitiveVariables(t *testing.T) {
	tests := []struct {
		name  string
		entry string
		want  bool
	}{
		{"qw prefix removed", "QW_SECRET=x", true},
		{"lowercase qw prefix removed", "qw_db_path=/x", true},
		{"google prefix removed", "GOOGLE_CLIENT_SECRET=y", true},
		{"secret marker removed", "DEMO_SECRET_KEY=z", true},
		{"token marker removed", "github_token=abc", true},
		{"anthropic api key kept", "ANTHROPIC_API_KEY=k", false},
		{"anthropic auth token kept", "ANTHROPIC_AUTH_TOKEN=t", false},
		{"claude config kept", "CLAUDE_CONFIG_DIR=/c", false},
		{"claude token kept", "CLAUDE_CODE_OAUTH_TOKEN=t", false},
		{"plain variable kept", "PATH=/usr/bin", false},
		{"entry without equals kept", "BARE", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isScrubbed(tt.entry); got != tt.want {
				t.Fatalf("isScrubbed(%q) = %v, want %v", tt.entry, got, tt.want)
			}
		})
	}
}

func TestScrubEnvKeepsOnlyAllowedEntriesInOrder(t *testing.T) {
	env := []string{"PATH=/bin", "QW_SECRET=x", "ANTHROPIC_API_KEY=k", "GOOGLE_CLIENT_SECRET=y", "HOME=/h"}

	got := scrubEnv(env)

	want := []string{"PATH=/bin", "ANTHROPIC_API_KEY=k", "HOME=/h"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("scrubEnv = %v, want %v", got, want)
	}
}

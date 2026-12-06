package infrastructure

import (
	"reflect"
	"testing"
)

func TestIsAllowedEntryPassesOnlyAllowlistedNames(t *testing.T) {
	tests := []struct {
		name  string
		entry string
		want  bool
	}{
		{"path allowed", "PATH=/usr/bin", true},
		{"home allowed", "HOME=/h", true},
		{"term allowed", "TERM=xterm", true},
		{"tmpdir allowed", "TMPDIR=/t", true},
		{"timezone allowed", "TZ=UTC", true},
		{"locale prefix allowed", "LC_CTYPE=UTF-8", true},
		{"anthropic api key allowed", "ANTHROPIC_API_KEY=k", true},
		{"anthropic auth token allowed", "ANTHROPIC_AUTH_TOKEN=t", true},
		{"claude config allowed", "CLAUDE_CONFIG_DIR=/c", true},
		{"claude oauth token allowed", "CLAUDE_CODE_OAUTH_TOKEN=t", true},
		{"qw prefix dropped", "QW_DB_PATH=/x", false},
		{"qw secret dropped", "QW_SECRET=x", false},
		{"google secret dropped", "GOOGLE_CLIENT_SECRET=y", false},
		{"aws key dropped", "AWS_ACCESS_KEY_ID=a", false},
		{"github token dropped", "GITHUB_TOKEN=g", false},
		{"random name dropped", "RANDOM_NAME=r", false},
		{"lowercase allowlisted name dropped", "path=/x", false},
		{"anthropic without separator dropped", "ANTHROPIC=1", false},
		{"entry without equals dropped", "PATH", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isAllowedEntry(tt.entry); got != tt.want {
				t.Fatalf("isAllowedEntry(%q) = %v, want %v", tt.entry, got, tt.want)
			}
		})
	}
}

func TestAllowlistEnvKeepsOnlyAllowedEntriesInOrder(t *testing.T) {
	env := []string{"PATH=/bin", "QW_SECRET=x", "ANTHROPIC_API_KEY=k", "GITHUB_TOKEN=g", "HOME=/h", "RANDOM=r"}

	got := allowlistEnv(env)

	want := []string{"PATH=/bin", "ANTHROPIC_API_KEY=k", "HOME=/h"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("allowlistEnv = %v, want %v", got, want)
	}
}

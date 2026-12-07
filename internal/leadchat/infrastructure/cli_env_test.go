package infrastructure

import (
	"reflect"
	"testing"
)

func kv(name, value string) string {
	return name + "=" + value
}

func TestIsAllowedEntryPassesOnlyAllowlistedNames(t *testing.T) {
	v := fakeValue()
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
		{"https proxy allowed", "HTTPS_PROXY=http://p", true},
		{"lowercase http proxy allowed", "http_proxy=http://p", true},
		{"no proxy allowed", "NO_PROXY=localhost", true},
		{"all proxy allowed", "ALL_PROXY=socks://p", true},
		{"node extra ca certs allowed", "NODE_EXTRA_CA_CERTS=/ca.pem", true},
		{"ssl cert file allowed", "SSL_CERT_FILE=/ca.pem", true},
		{"ssl cert dir allowed", "SSL_CERT_DIR=/certs", true},
		{"mixed case proxy name dropped", "Https_Proxy=http://p", false},
		{"locale prefix allowed", "LC_CTYPE=UTF-8", true},
		{"anthropic api var kept", kv("ANTHROPIC_API_KEY", v), true},
		{"anthropic auth var kept", kv("ANTHROPIC_AUTH_TOKEN", v), true},
		{"claude config allowed", "CLAUDE_CONFIG_DIR=/c", true},
		{"claude oauth var kept", kv("CLAUDE_CODE_OAUTH_TOKEN", v), true},
		{"qw prefix dropped", "QW_DB_PATH=/x", false},
		{"qw secret dropped", kv("QW_SECRET", v), false},
		{"google client secret dropped", kv("GOOGLE_CLIENT_SECRET", v), false},
		{"aws access id dropped", kv("AWS_ACCESS_KEY_ID", v), false},
		{"github token var dropped", kv("GITHUB_TOKEN", v), false},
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
	v := fakeValue()
	env := []string{
		"PATH=/bin", kv("QW_SECRET", v), kv("ANTHROPIC_API_KEY", v), kv("GITHUB_TOKEN", v),
		"HOME=/h", "RANDOM=r", "HTTPS_PROXY=http://p", kv("AWS_SECRET_ACCESS_KEY", v),
	}

	got := allowlistEnv(env)

	want := []string{"PATH=/bin", kv("ANTHROPIC_API_KEY", v), "HOME=/h", "HTTPS_PROXY=http://p"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("allowlistEnv = %v, want %v", got, want)
	}
}

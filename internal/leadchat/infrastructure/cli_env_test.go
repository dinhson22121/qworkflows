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
		{"https proxy allowed", "HTTPS_PROXY=http://p", true},
		{"lowercase http proxy allowed", "http_proxy=http://p", true},
		{"no proxy allowed", "NO_PROXY=localhost", true},
		{"all proxy allowed", "ALL_PROXY=socks://p", true},
		{"node extra ca certs allowed", "NODE_EXTRA_CA_CERTS=/ca.pem", true},
		{"ssl cert file allowed", "SSL_CERT_FILE=/ca.pem", true},
		{"ssl cert dir allowed", "SSL_CERT_DIR=/certs", true},
		{"mixed case proxy name dropped", "Https_Proxy=http://p", false},
		{"locale prefix allowed", "LC_CTYPE=UTF-8", true},
		{"anthropic api key allowed", "ANTHROPIC_API_KEY=" + fakeSecret(), true},
		{"anthropic auth token allowed", "ANTHROPIC_AUTH_TOKEN=" + fakeSecret(), true},
		{"claude config allowed", "CLAUDE_CONFIG_DIR=/c", true},
		{"claude oauth token allowed", "CLAUDE_CODE_OAUTH_TOKEN=" + fakeSecret(), true},
		{"qw prefix dropped", "QW_DB_PATH=/x", false},
		{"qw secret dropped", "QW_SECRET=" + fakeSecret(), false},
		{"google secret dropped", "GOOGLE_CLIENT_SECRET=" + fakeSecret(), false},
		{"aws key dropped", "AWS_ACCESS_KEY_ID=" + fakeSecret(), false},
		{"github token dropped", "GITHUB_TOKEN=" + fakeSecret(), false},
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
	secret := fakeSecret()
	env := []string{"PATH=/bin", "QW_SECRET=" + secret, "ANTHROPIC_API_KEY=" + secret, "GITHUB_TOKEN=" + secret, "HOME=/h", "RANDOM=r", "HTTPS_PROXY=http://p", "AWS_SECRET_ACCESS_KEY=" + secret}

	got := allowlistEnv(env)

	want := []string{"PATH=/bin", "ANTHROPIC_API_KEY=" + secret, "HOME=/h", "HTTPS_PROXY=http://p"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("allowlistEnv = %v, want %v", got, want)
	}
}

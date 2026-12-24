package domain

import (
	"strings"
	"testing"
)

var weakSecretValue = "Xk9fQ2mZr7Lp4Wd8"

var principleReadableCases = []redactCase{
	{name: "go struct literal with key field", input: "entry := Item{Key: item.ID, Name: \"alpha\", Active: true}"},
	{name: "js object with key and session fields", input: `const cfg = { key: "status", session: currentId, label: "ok" };`},
	{name: "python key lambda argument", input: "items.sort(key=lambda x: x.name)"},
	{name: "yaml primary and foreign key", input: "primary_key: true\nforeign_key: user_id"},
	{name: "sort key with column name", input: "sort_key: created_at"},
	{name: "token count assignment", input: "token_count = 42"},
	{name: "cookie name assignment", input: `cookie_name = "qw_lang"`},
	{name: "session id with identifier value", input: "session_id: qw_lang_theme_v2"},
	{name: "password hint count", input: "password_hint_count=3"},
	{name: "cache key call expression", input: "cache_key = build_cache_key(user)"},
	{name: "short weak value stays visible", input: "DB_PASS=hunter"},
	{name: "weak key with inline literal and plain value", input: "{ key: abc, n: 1 }"},
}

var principleHiddenCases = []redactCase{
	{name: "weak key with secret-like value inside an object literal", input: "{ session: " + weakSecretValue + ", label: \"ok\" }", want: "{ session: " + RedactedMarker + ", label: \"ok\" }"},
	{name: "weak auth key with secret-like value", input: "auth=" + weakSecretValue, want: "auth=" + RedactedMarker},
	{name: "weak cookie key hides the whole line after the secret word", input: "cookie: a1b2c3d4e5f6g7h8 tail", want: "cookie: " + RedactedMarker},
	{name: "weak db pass key with secret-like value", input: "DB_PASS=" + weakSecretValue, want: "DB_PASS=" + RedactedMarker},
	{name: "strong password yaml line hides to end of line", input: "Password: a, b c", want: "Password: " + RedactedMarker},
	{name: "strong password inside object literal stops at comma", input: "{password: hunter2, n: 1}", want: "{password: " + RedactedMarker + ", n: 1}"},
	{name: "strong token count with short value is hidden", input: "token: 1200", want: "token: " + RedactedMarker},
}

var principleFormCases = []redactCase{
	{name: "curl user option hides only the password", input: "curl -u admin:SuperSecretPass99 https://api.example.com/v1", want: "curl -u admin:" + RedactedMarker + " https://api.example.com/v1"},
	{name: "curl long user option hides only the password", input: "curl --user admin:SuperSecretPass99 https://api.example.com/v1", want: "curl --user admin:" + RedactedMarker + " https://api.example.com/v1"},
	{name: "curl user option without colon is untouched", input: "curl -u token https://x.example/a"},
	{name: "curl url option is untouched", input: "curl --url https://a.example/c"},
	{name: "docker login dash p value is redacted", input: "docker login -u dev -p DockerPass123456 ghcr.io", want: "docker login -u dev -p " + RedactedMarker + " ghcr.io"},
	{name: "podman login dash p value is redacted", input: "podman login -p PodmanPass99 quay.io", want: "podman login -p " + RedactedMarker + " quay.io"},
	{name: "docker run port mapping is untouched", input: "docker run -p 8080:80 nginx"},
	{name: "redis cli dash a value is redacted", input: "redis-cli -a RedisSecret9988 ping", want: "redis-cli -a " + RedactedMarker + " ping"},
	{name: "redis cli without auth is untouched", input: "redis-cli ping"},
	{name: "google oauth access token is redacted", input: "token is ya29.a0AfH6SMB" + strings.Repeat("x", 40), want: "token is " + RedactedMarker},
	{name: "sendgrid key is redacted", input: "SG." + strings.Repeat("a", 22) + "." + strings.Repeat("b", 43), want: RedactedMarker},
	{name: "digitalocean pat is redacted", input: "dop_v1_" + strings.Repeat("ab12", 16), want: RedactedMarker},
	{name: "telegram bot url keeps host and method", input: "https://api.telegram.org/bot123456789:AAH" + strings.Repeat("q", 32) + "/sendMessage", want: "https://api.telegram.org/" + RedactedMarker + "/sendMessage"},
	{name: "url password containing at sign hides up to the last at", input: "postgres://app:p@ssword123@db.internal:5432/prod", want: "postgres://app:" + RedactedMarker + "@db.internal:5432/prod"},
	{name: "url password stops at quote in json", input: `{"url": "https://u:pw1@h.example/x", "y": "a@b"}`, want: `{"url": "https://u:` + RedactedMarker + `@h.example/x", "y": "a@b"}`},
}

func TestRedactLeavesCodeAndWeakValuesReadable(t *testing.T) {
	assertRedactCases(t, principleReadableCases)
}

func TestRedactHidesStrongAndSecretLikeWeakValues(t *testing.T) {
	assertRedactCases(t, principleHiddenCases)
}

func TestRedactHidesNewCommandAndTokenForms(t *testing.T) {
	assertRedactCases(t, principleFormCases)
}

func assertRedactCases(t *testing.T, cases []redactCase) {
	t.Helper()
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			want := tt.want
			if want == "" {
				want = tt.input
			}
			if got := Redact(tt.input); got != want {
				t.Fatalf("Redact(%q) = %q, want %q", tt.input, got, want)
			}
		})
	}
}

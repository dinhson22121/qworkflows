package domain

import "testing"

func TestAllowlistMatchesEmailsCaseInsensitivelyAndTrimsWhitespace(t *testing.T) {
	allowlist := NewAllowlist([]string{"  Owner@Example.com ", "", "  "})

	if !allowlist.Allows("owner@example.COM") {
		t.Fatal("expected case-insensitive match for allowlisted email")
	}
	if !allowlist.Allows(" OWNER@example.com") {
		t.Fatal("expected whitespace-tolerant match for allowlisted email")
	}
}

func TestAllowlistRejectsUnknownEmails(t *testing.T) {
	allowlist := NewAllowlist([]string{"owner@example.com"})

	if allowlist.Allows("intruder@example.com") {
		t.Fatal("unknown email must be rejected")
	}
	if allowlist.Allows("") {
		t.Fatal("empty email must be rejected")
	}
}

func TestEmptyAllowlistRejectsEveryEmail(t *testing.T) {
	allowlist := NewAllowlist(nil)

	if allowlist.Allows("owner@example.com") {
		t.Fatal("empty allowlist must fail closed")
	}
}

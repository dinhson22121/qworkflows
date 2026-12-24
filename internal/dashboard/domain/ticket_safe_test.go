package domain_test

import (
	"testing"
	"unicode/utf8"

	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

func TestStripTicketPrefixKeepsTextWhoseUppercaseHasAnotherLength(t *testing.T) {
	const text = "ı x"

	got := domain.StripTicketPrefix(text, "I")

	if got != text || !utf8.ValidString(got) {
		t.Fatalf("StripTicketPrefix(%q, I) = %q, want the text unchanged", text, got)
	}
}

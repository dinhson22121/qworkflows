package application

import (
	"strings"
	"testing"
)

func TestThreadTitleIsOneRedactedLineCutToLimit(t *testing.T) {
	redact := func(s string) string { return strings.ReplaceAll(s, "SECRET", "***") }

	got := threadTitle("Review\n  progress SECRET on   QES-142", redact)
	if got != "Review progress *** on QES-142" {
		t.Fatalf("title = %q", got)
	}

	long := threadTitle(strings.Repeat("ä", maxTitleRunes+10), nil)
	if len([]rune(long)) != maxTitleRunes+1 || !strings.HasSuffix(long, "…") {
		t.Fatalf("long title not cut to %d runes plus ellipsis: %d runes", maxTitleRunes, len([]rune(long)))
	}
}

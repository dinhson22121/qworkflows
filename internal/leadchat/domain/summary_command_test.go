package domain

import (
	"strings"
	"testing"
)

func TestSummaryRedactsBeforeCollapsingWhitespace(t *testing.T) {
	command := "curl -u \\\n  " + summaryProbeSecret
	redact := func(text string) string {
		return strings.ReplaceAll(text, "\\\n  "+summaryProbeSecret, "\\\n  [REDACTED]")
	}

	got := SummarizeTextRedacted(command, redact)

	if got != `curl -u \ [REDACTED]` {
		t.Fatalf("summary = %q", got)
	}
}

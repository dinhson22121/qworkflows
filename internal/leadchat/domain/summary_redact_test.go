package domain

import (
	"strings"
	"testing"
)

const summaryProbeSecret = "Summ" + "Pass" + "77q"

func maskProbeSecret(text string) string {
	return strings.ReplaceAll(text, summaryProbeSecret, "[REDACTED]")
}

func summaryRequests(prefix string) []ToolRequest {
	return []ToolRequest{
		{ToolName: "Bash", Input: map[string]any{"command": prefix}},
		{ToolName: "WebFetch", Input: map[string]any{"url": prefix}},
		{ToolName: "Write", Input: map[string]any{"file_path": prefix}},
		{ToolName: "Search", Input: map[string]any{"query": prefix}},
	}
}

func TestSummaryRedactsSecretAtEveryOffsetAroundTheCut(t *testing.T) {
	for offset := maxSummaryRunes - 25; offset <= maxSummaryRunes+25; offset++ {
		prefix := strings.Repeat("c", offset) + " " + summaryProbeSecret + "/tail"
		for _, req := range summaryRequests(prefix) {
			got := SummarizeRedacted(req, maskProbeSecret)
			if strings.Contains(got, summaryProbeSecret[:3]) {
				t.Fatalf("offset %d, tool %s: secret prefix visible in %q", offset, req.ToolName, got)
			}
		}
	}
}

func TestSummaryStillTruncatesAfterRedacting(t *testing.T) {
	req := ToolRequest{ToolName: "Bash", Input: map[string]any{"command": strings.Repeat("x", 1000)}}
	if got := SummarizeRedacted(req, maskProbeSecret); len([]rune(got)) != maxSummaryRunes {
		t.Fatalf("summary runes = %d, want %d", len([]rune(got)), maxSummaryRunes)
	}
}

package domain

import (
	"testing"
	"time"
)

func TestTokensSinceCountsOnlyUsageAtOrAfterStartAcrossMidnight(t *testing.T) {
	midnight := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	agent := newAgent(KindLead, "session-1", "", "/work/demo")
	entries := []Entry{
		{MessageID: "m1", Model: "claude-opus-4", Timestamp: midnight.Add(-time.Minute), Usage: &TokenUsage{Input: 100}},
		{MessageID: "m2", Model: "claude-opus-4", Timestamp: midnight, Usage: &TokenUsage{Input: 7}},
		{MessageID: "m3", Model: "claude-haiku-4", Timestamp: midnight.Add(time.Hour), Usage: &TokenUsage{Output: 3}},
		{Model: "claude-haiku-4", Timestamp: midnight.Add(2 * time.Hour), Usage: &TokenUsage{Output: 2}},
		{Model: "claude-haiku-4", Timestamp: midnight.Add(-time.Hour), Usage: &TokenUsage{Output: 50}},
		{MessageID: "m4", Model: "claude-opus-4", Usage: &TokenUsage{Input: 999}},
	}
	for _, entry := range entries {
		agent.applyUsage(entry)
	}

	got := agent.TokensSince(midnight)

	if got["claude-opus-4"].Total() != 7 || got["claude-haiku-4"].Total() != 5 {
		t.Fatalf("TokensSince = %+v", got)
	}
	if agent.TotalTokens().Total() != 100+7+3+2+50+999 {
		t.Fatalf("lifetime tokens changed: %+v", agent.TotalTokens())
	}
}

func TestTokensSinceUsesLatestRecordedUsageForRepeatedMessageID(t *testing.T) {
	start := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	agent := newAgent(KindLead, "session-1", "", "/work/demo")
	agent.applyUsage(Entry{MessageID: "m1", Model: "claude-opus-4", Timestamp: start.Add(time.Minute), Usage: &TokenUsage{Input: 5}})
	agent.applyUsage(Entry{MessageID: "m1", Model: "claude-opus-4", Timestamp: start.Add(2 * time.Minute), Usage: &TokenUsage{Input: 9}})

	got := agent.TokensSince(start)

	if got["claude-opus-4"].Total() != 9 {
		t.Fatalf("TokensSince = %+v, want 9", got)
	}
}

func TestResetTranscriptClearsTimedUsage(t *testing.T) {
	start := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	agent := newAgent(KindLead, "session-1", "", "/work/demo")
	agent.applyUsage(Entry{Model: "claude-opus-4", Timestamp: start, Usage: &TokenUsage{Input: 5}})

	agent.ResetTranscript()

	if len(agent.TokensSince(start)) != 0 {
		t.Fatal("timed usage survived reset")
	}
}

package domain

import (
	"testing"
	"time"
)

func TestUsageByRateSinceCountsOnlyUsageAtOrAfterStartAcrossMidnight(t *testing.T) {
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

	got := agent.UsageByRateSince(midnight)

	if got[UsageRate{Model: "claude-opus-4"}].Total() != 7 || got[UsageRate{Model: "claude-haiku-4"}].Total() != 5 {
		t.Fatalf("UsageByRateSince = %+v", got)
	}
	if agent.TotalTokens().Total() != 100+7+3+2+50+999 {
		t.Fatalf("lifetime tokens changed: %+v", agent.TotalTokens())
	}
}

func TestUsageByRateSinceUsesLatestRecordedUsageForRepeatedMessageID(t *testing.T) {
	start := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	agent := newAgent(KindLead, "session-1", "", "/work/demo")
	agent.applyUsage(Entry{MessageID: "m1", Model: "claude-opus-4", Timestamp: start.Add(time.Minute), Usage: &TokenUsage{Input: 5}})
	agent.applyUsage(Entry{MessageID: "m1", Model: "claude-opus-4", Timestamp: start.Add(2 * time.Minute), Usage: &TokenUsage{Input: 9}})

	got := agent.UsageByRateSince(start)

	if got[UsageRate{Model: "claude-opus-4"}].Total() != 9 {
		t.Fatalf("UsageByRateSince = %+v, want 9", got)
	}
}

func TestResetTranscriptClearsTimedUsage(t *testing.T) {
	start := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	agent := newAgent(KindLead, "session-1", "", "/work/demo")
	agent.applyUsage(Entry{Model: "claude-opus-4", Timestamp: start, Usage: &TokenUsage{Input: 5}})

	agent.ResetTranscript()

	if len(agent.UsageByRateSince(start)) != 0 {
		t.Fatal("timed usage survived reset")
	}
}

func TestUsageByRateSeparatesLongPromptsAndFastMode(t *testing.T) {
	const model = "claude-haiku-5-5"
	agent := newAgent(KindLead, "session-1", "", "/work/demo")
	agent.applyUsage(Entry{MessageID: "m1", Model: model, Usage: &TokenUsage{Input: 1, CacheRead: LongPromptTokens - 1, Output: 9}})
	agent.applyUsage(Entry{MessageID: "m2", Model: model, Usage: &TokenUsage{Input: 1, CacheRead: LongPromptTokens}})
	agent.applyUsage(Entry{Model: model, Fast: true, Usage: &TokenUsage{Output: 3}})

	got := agent.UsageByRate()

	want := map[UsageRate]int64{
		{Model: model}:                   LongPromptTokens + 9,
		{Model: model, LongPrompt: true}: LongPromptTokens + 1,
		{Model: model, Fast: true}:       3,
	}
	if len(got) != len(want) {
		t.Fatalf("UsageByRate() = %+v, want %+v", got, want)
	}
	for rate, tokens := range want {
		if got[rate].Total() != tokens {
			t.Errorf("tokens at %+v = %d, want %d", rate, got[rate].Total(), tokens)
		}
	}
}

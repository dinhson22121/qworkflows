package application

import (
	"fmt"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

func usageAt(t *testing.T, agent *domain.Agent, id string, at time.Time, input int) {
	t.Helper()
	line := fmt.Sprintf(`{"type":"assistant","timestamp":"%s","message":{"id":"%s","model":"claude-opus-5-6","usage":{"input_tokens":%d}}}`,
		at.Format(time.RFC3339), id, input)
	entry, ok := domain.ParseEntry([]byte(line))
	if !ok {
		t.Fatalf("line does not parse: %s", line)
	}
	agent.ApplyEntry(entry)
}

func TestSummarizeKeepsTodayByHourAndTheLastQuarterHour(t *testing.T) {
	loc := time.FixedZone("ict", 7*3600)
	now := time.Date(2026, 12, 25, 14, 30, 0, 0, loc)
	agent := domain.NewLead("s", "p")
	usageAt(t, agent, "yesterday", now.Add(-20*time.Hour), 1000)
	usageAt(t, agent, "morning", now.Add(-5*time.Hour), 200)
	usageAt(t, agent, "edge", now.Add(-20*time.Minute), 30)
	usageAt(t, agent, "recent", now.Add(-10*time.Minute), 4)
	usageAt(t, agent, "later", now.Add(-time.Minute), 1)

	got := Summarize(agent, now)

	want := map[int]int64{9: 200, 14: 35}
	if len(got.UsageByHour) != len(want) {
		t.Fatalf("hours = %v, want %v", got.UsageByHour, want)
	}
	for hour, tokens := range want {
		var sum domain.TokenUsage
		for _, usage := range got.UsageByHour[hour] {
			sum = sum.Add(usage)
		}
		if sum.Total() != tokens {
			t.Errorf("hour %d = %d, want %d", hour, sum.Total(), tokens)
		}
	}
	if got.RecentTokens != 5 {
		t.Errorf("recent = %d, want 5", got.RecentTokens)
	}
}

func TestSummarizeHasNoHoursForAnAgentThatDidNothingToday(t *testing.T) {
	now := time.Date(2026, 12, 25, 14, 30, 0, 0, time.UTC)
	agent := domain.NewLead("s", "p")
	usageAt(t, agent, "old", now.Add(-48*time.Hour), 1000)

	got := Summarize(agent, now)

	if got.UsageByHour != nil || got.RecentTokens != 0 {
		t.Errorf("hours = %v recent = %d, want none", got.UsageByHour, got.RecentTokens)
	}
}

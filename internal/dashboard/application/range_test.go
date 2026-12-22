package application

import (
	"context"
	"testing"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

func TestRangeTotalsUseWindowedUsageForTodayAndWeek(t *testing.T) {
	rate := agentsapp.UsageRate{Model: "claude-sonnet-4-6"}
	longAgent := runningAgent("long", "dev")
	longAgent.Tokens = agentsapp.TokenUsage{Input: 100000}
	longAgent.Usage = map[agentsapp.UsageRate]agentsapp.TokenUsage{rate: {Input: 100000}}
	longAgent.UsageToday = map[agentsapp.UsageRate]agentsapp.TokenUsage{rate: {Input: 1500}}
	longAgent.UsageWeek = map[agentsapp.UsageRate]agentsapp.TokenUsage{rate: {Input: 25000}}

	idleInWindow := finishedAgent(runningAgent("idle", "dev"), testNow)
	idleInWindow.Tokens = agentsapp.TokenUsage{Input: 50000}
	idleInWindow.Usage = map[agentsapp.UsageRate]agentsapp.TokenUsage{rate: {Input: 50000}}

	weekOnly := finishedAgent(runningAgent("week-only", "dev"), testNow)
	weekOnly.Tokens = agentsapp.TokenUsage{Input: 9000}
	weekOnly.Usage = map[agentsapp.UsageRate]agentsapp.TokenUsage{rate: {Input: 9000}}
	weekOnly.UsageWeek = map[agentsapp.UsageRate]agentsapp.TokenUsage{rate: {Input: 4000}}

	agents := []agentsapp.Summary{longAgent, idleInWindow, weekOnly}
	tests := []struct {
		rng        Range
		wantTokens int64
		wantAgents int
	}{
		{rng: RangeLive, wantTokens: 100000, wantAgents: 1},
		{rng: RangeToday, wantTokens: 1500, wantAgents: 1},
		{rng: RangeWeek, wantTokens: 29000, wantAgents: 2},
	}
	for _, tt := range tests {
		t.Run(string(tt.rng), func(t *testing.T) {
			overview := builderWith(agents, &fakeInspector{}).Execute(context.Background(), tt.rng, testNow)

			if overview.TotalTokens != tt.wantTokens {
				t.Errorf("TotalTokens = %d, want %d", overview.TotalTokens, tt.wantTokens)
			}
			var sonnetAgents int
			for _, m := range overview.Models {
				if m.Family == agentsapp.FamilySonnet {
					sonnetAgents = m.Agents
				}
			}
			if sonnetAgents != tt.wantAgents {
				t.Errorf("sonnet Agents = %d, want %d", sonnetAgents, tt.wantAgents)
			}
			if overview.Range != tt.rng {
				t.Errorf("Range = %q, want %q", overview.Range, tt.rng)
			}
		})
	}
}

func TestAgentsInRangeUnknownRangeFallsBackToRunning(t *testing.T) {
	running := []agentsapp.Summary{runningAgent("A", "dev")}
	all := append(running, finishedAgent(runningAgent("B", "dev"), testNow))

	got := agentsInRange(all, running, Range("bogus"), testNow)

	if len(got) != 1 || got[0].ID != "A" {
		t.Errorf("agentsInRange(bogus) = %+v, want running only", got)
	}
}

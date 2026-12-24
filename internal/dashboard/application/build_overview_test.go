package application

import (
	"context"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

func TestOverviewRangeAndEmptyStateDefaults(t *testing.T) {
	overview := builderWith(nil, &fakeInspector{}).Execute(context.Background(), RangeWeek, testNow)

	if overview.Range != RangeWeek || overview.TotalCost != 0 {
		t.Errorf("overview = %+v", overview)
	}
	if overview.Models == nil || overview.Agents == nil {
		t.Errorf("slices should be non-nil for JSON")
	}
}

func TestOverviewExcludesFinishedAgentOlderThanSevenDays(t *testing.T) {
	active := withUsage(runningAgent("live-1", "dev"), "opus", 100)
	active.Project = "proj-a"
	active.Branch = "feat/x"

	old := withUsage(finishedAgent(runningAgent("old-1", "dev"), testNow.Add(-10*24*time.Hour)), "opus", 900)
	old.Project = "proj-a"
	old.Branch = "feat/x"
	old.UsageToday = nil
	old.UsageWeek = nil

	for _, rng := range []Range{RangeLive, RangeToday, RangeWeek} {
		ov := builderWith([]agentsapp.Summary{active, old}, &fakeInspector{}).Execute(context.Background(), rng, testNow)
		if len(ov.Work) != 1 || ov.Work[0].AgentCount != 1 {
			t.Fatalf("range=%s: work cards = %+v, want only active agent (old agent excluded)", rng, ov.Work)
		}
		if ov.TotalTokens > 100 {
			t.Fatalf("range=%s: TotalTokens = %d, old agent leaked into totals", rng, ov.TotalTokens)
		}
	}
}

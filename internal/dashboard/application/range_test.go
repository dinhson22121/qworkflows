package application

import (
	"context"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

func TestRangeTotalsCoverLiveTodayAndWeekBoundaries(t *testing.T) {
	midnight := domain.StartOfDay(testNow)
	agents := []agentsapp.Summary{
		withUsage(runningAgent("A", "dev"), "sonnet", 1000),
		withUsage(finishedAgent(runningAgent("B", "dev"), midnight), "sonnet", 20000),
		withUsage(finishedAgent(runningAgent("C", "dev"), midnight.Add(-time.Nanosecond)), "sonnet", 300000),
		withUsage(finishedAgent(runningAgent("D", "dev"), testNow.Add(-weekWindow)), "sonnet", 4000000),
		withUsage(finishedAgent(runningAgent("E", "dev"), testNow.Add(-weekWindow-time.Nanosecond)), "sonnet", 50000000),
	}
	tests := []struct {
		rng  Range
		want int64
	}{
		{rng: RangeLive, want: 1000},
		{rng: RangeToday, want: 21000},
		{rng: RangeWeek, want: 4321000},
	}
	for _, tt := range tests {
		t.Run(string(tt.rng), func(t *testing.T) {
			overview := builderWith(agents, nil, true, &fakeInspector{}).Execute(context.Background(), tt.rng, testNow)

			if overview.TotalTokens != tt.want {
				t.Errorf("TotalTokens = %d, want %d", overview.TotalTokens, tt.want)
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

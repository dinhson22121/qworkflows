package application

import (
	"context"
	"reflect"
	"testing"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

func TestOverviewUsesDefaultTeamsWhenNoneConfigured(t *testing.T) {
	builder := builderWith(nil, &fakeInspector{})

	if got := builder.teams(); !reflect.DeepEqual(got, defaultTeams) {
		t.Errorf("teams() = %v, want defaults", got)
	}
}

func TestOverviewCustomTeamsLimitRoomsButNotAgentRows(t *testing.T) {
	dev := withUsage(runningAgent("D", "dev"), "sonnet", 1)
	builder := builderWith([]agentsapp.Summary{dev, runningAgent("Q", "qa")}, &fakeInspector{})
	builder.Teams = []string{"dev"}

	overview := builder.Execute(context.Background(), RangeLive, testNow)

	if got := roomNames(overview.Rooms); !reflect.DeepEqual(got, []string{"dev"}) {
		t.Errorf("rooms = %v, want [dev]", got)
	}
	if len(overview.Agents) != 2 {
		t.Errorf("agents = %d, want 2", len(overview.Agents))
	}
}

func TestOverviewRangeAndEmptyStateDefaults(t *testing.T) {
	overview := builderWith(nil, &fakeInspector{}).Execute(context.Background(), RangeWeek, testNow)

	if overview.Range != RangeWeek || overview.TotalCost != 0 {
		t.Errorf("overview = %+v", overview)
	}
	if overview.Models == nil || overview.Agents == nil {
		t.Errorf("slices should be non-nil for JSON")
	}
}

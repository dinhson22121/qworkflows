package application

import (
	"context"
	"reflect"
	"testing"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	qgatedomain "github.com/dinhson22121/qworkflows/internal/qgateruns/domain"
)

func TestOverviewReportsQgateDisconnected(t *testing.T) {
	overview := builderWith(nil, nil, false, &fakeInspector{}).Execute(context.Background(), RangeLive, testNow)

	if overview.QgateConnected {
		t.Errorf("QgateConnected = true, want false")
	}
}

func TestOverviewUsesDefaultTeamsWhenNoneConfigured(t *testing.T) {
	builder := builderWith(nil, nil, true, &fakeInspector{})

	if got := builder.teams(); !reflect.DeepEqual(got, defaultTeams) {
		t.Errorf("teams() = %v, want defaults", got)
	}
}

func TestOverviewCustomTeamsLimitRoomsButNotAgentRows(t *testing.T) {
	dev := withUsage(runningAgent("D", "dev"), "sonnet", 1)
	item := qgateRun(3, "TM-2-x", "TM-2", "running", testNow)
	builder := builderWith([]agentsapp.Summary{dev}, []qgatedomain.WorkItem{item}, true, &fakeInspector{})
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
	overview := builderWith(nil, nil, true, &fakeInspector{}).Execute(context.Background(), RangeWeek, testNow)

	if overview.Range != RangeWeek || overview.TotalCost != 0 {
		t.Errorf("overview = %+v", overview)
	}
	if overview.Models == nil || overview.Agents == nil {
		t.Errorf("slices should be non-nil for JSON")
	}
}

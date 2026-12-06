package application

import (
	"context"
	"reflect"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
	qgatedomain "github.com/dinhson22121/qworkflows/internal/qgateruns/domain"
)

func TestKPIsCountRunningAgentsTeamsAndFamilies(t *testing.T) {
	lead := withUsage(leadAgent("L"), "sonnet", 100)
	dev := withUsage(runningAgent("D", "dev"), "opus", 300)
	dev.Project = "other-project"
	done := finishedAgent(runningAgent("F", "qa"), testNow.Add(-time.Hour))
	agents := []agentsapp.Summary{lead, dev, done}
	item := qgateRun(9, "TM-1-x", "TM-1", "running", testNow)

	overview := builderWith(agents, []qgatedomain.WorkItem{item}, true, &fakeInspector{}).Execute(context.Background(), RangeLive, testNow)

	kpis := overview.KPIs
	if kpis.RunningAgents != 3 || kpis.Leads != 1 || kpis.Subagents != 1 || kpis.QgateRuns != 1 {
		t.Errorf("counts = %+v", kpis)
	}
	if kpis.Sessions != 1 || kpis.Projects != 2 {
		t.Errorf("sessions/projects = %d/%d, want 1/2", kpis.Sessions, kpis.Projects)
	}
	if kpis.TotalTeams != 7 || kpis.StaffedTeams != 3 {
		t.Errorf("teams staffed/total = %d/%d, want 3/7", kpis.StaffedTeams, kpis.TotalTeams)
	}
	if !reflect.DeepEqual(kpis.EmptyTeams, []string{"qa", "ba", "design", "research"}) {
		t.Errorf("empty teams = %v", kpis.EmptyTeams)
	}
	if kpis.Tokens != 400 || kpis.TopFamily != agentsdomain.FamilyOpus || kpis.TopFamilyPercent != 75 {
		t.Errorf("token kpis = %d/%q/%d", kpis.Tokens, kpis.TopFamily, kpis.TopFamilyPercent)
	}
}

func TestKPIsWithoutTokensHaveNoTopFamily(t *testing.T) {
	overview := builderWith(nil, nil, false, &fakeInspector{}).Execute(context.Background(), RangeLive, testNow)

	if overview.KPIs.TopFamily != "" || overview.KPIs.TopFamilyPercent != 0 {
		t.Errorf("top family = %q/%d, want empty", overview.KPIs.TopFamily, overview.KPIs.TopFamilyPercent)
	}
	if overview.KPIs.EmptyTeams == nil || len(overview.KPIs.EmptyTeams) != 7 {
		t.Errorf("empty teams = %v, want all non-other teams", overview.KPIs.EmptyTeams)
	}
}

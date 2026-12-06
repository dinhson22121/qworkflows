package application

import (
	"math"
	"reflect"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
	qgateapp "github.com/dinhson22121/qworkflows/internal/qgateruns/application"
	qgatedomain "github.com/dinhson22121/qworkflows/internal/qgateruns/domain"
)

func buildWorkspaceWith(agents []agentsapp.Summary, items []qgatedomain.WorkItem, limits LimitsReader) BuildWorkspace {
	return BuildWorkspace{
		Agents:          fakeAgents{agents: agents},
		Qgate:           fakeQgate{snapshot: qgateapp.Snapshot{Items: items, Connected: true}},
		Limits:          limits,
		PricePerMillion: testPrices,
	}
}

func TestWorkspaceKPIsCountRunningAgentsAndQgateInProgress(t *testing.T) {
	lead := withUsage(demoLead("lead-alice", agentsdomain.StatusRunning, testNow), agentsdomain.FamilyOpus, 10)
	sub := withUsage(demoSub("sub-alice", lead.ID, agentsdomain.StatusRunning, testNow, testNow), agentsdomain.FamilySonnet, 20)
	done := withUsage(demoSub("sub-done", lead.ID, agentsdomain.StatusFinished, testNow, testNow), agentsdomain.FamilyHaiku, 5)
	items := []qgatedomain.WorkItem{
		qgateRun(1, "feature/demo", "DEMO-1", "running", testNow),
		qgateRun(2, "feature/alice", "DEMO-2", "passed", testNow),
	}

	workspace := buildWorkspaceWith([]agentsapp.Summary{lead, sub, done}, items, nil).Execute("", testNow)

	want := WorkspaceKPIs{RunningAgents: 3, Leads: 1, Subagents: 1, QgateRuns: 1, TokensToday: 35, TopFamily: agentsdomain.FamilySonnet, TopPercent: 57}
	if workspace.KPIs != want {
		t.Fatalf("KPIs = %+v, want %+v", workspace.KPIs, want)
	}
	if !workspace.QgateConnected {
		t.Error("QgateConnected = false, want true")
	}
}

func TestWorkspaceTokensTodayCountsOnlyUsageAfterMidnightForAgentSpanningDays(t *testing.T) {
	spanning := withUsage(demoLead("lead-alice", agentsdomain.StatusRunning, testNow), agentsdomain.FamilySonnet, 1000)
	spanning.TodayByFamily = map[string]agentsdomain.TokenUsage{agentsdomain.FamilySonnet: {Input: 10}}
	idle := withUsage(demoLead("lead-old", agentsdomain.StatusFinished, testNow), agentsdomain.FamilySonnet, 500)
	idle.TodayByFamily = nil

	workspace := buildWorkspaceWith([]agentsapp.Summary{spanning, idle}, nil, nil).Execute("", testNow)

	if workspace.KPIs.TokensToday != 10 || workspace.TotalTokens != 10 {
		t.Fatalf("tokens today = %d, total = %d; want 10 and 10", workspace.KPIs.TokensToday, workspace.TotalTokens)
	}
	if math.Abs(workspace.TotalCost-3e-05) > 1e-12 {
		t.Errorf("cost = %v, want only today's tokens priced", workspace.TotalCost)
	}
}

func TestWorkspaceModelsAndCostFromTodayUsage(t *testing.T) {
	lead := withUsage(demoLead("lead-alice", agentsdomain.StatusRunning, testNow), agentsdomain.FamilyOpus, 1_000_000)
	sub := withUsage(demoSub("sub-alice", lead.ID, agentsdomain.StatusRunning, testNow, testNow), agentsdomain.FamilySonnet, 2_000_000)

	workspace := buildWorkspaceWith([]agentsapp.Summary{lead, sub}, nil, nil).Execute("", testNow)

	if workspace.TotalTokens != 3_000_000 || workspace.TotalCost != 21 {
		t.Fatalf("total tokens = %d, cost = %v; want 3000000 and 21", workspace.TotalTokens, workspace.TotalCost)
	}
	wantFamilies := []string{agentsdomain.FamilyOpus, agentsdomain.FamilySonnet, agentsdomain.FamilyHaiku}
	gotFamilies := make([]string, 0, len(workspace.Models))
	for _, model := range workspace.Models {
		gotFamilies = append(gotFamilies, model.Family)
	}
	if !reflect.DeepEqual(gotFamilies, wantFamilies) {
		t.Fatalf("model families = %v, want %v", gotFamilies, wantFamilies)
	}
}

func TestWorkspaceLimitsOnlyWhenReaderReturnsValue(t *testing.T) {
	value := Limits{FiveHourPercent: 40, FiveHourResets: time.Hour, SevenDayPercent: 15, SevenDayResets: testNow}
	tests := []struct {
		name    string
		limits  LimitsReader
		wantNil bool
	}{
		{"nil reader hides limits", nil, true},
		{"reader without value hides limits", fakeLimits{limits: value, ok: false}, true},
		{"reader with value exposes limits", fakeLimits{limits: value, ok: true}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			workspace := buildWorkspaceWith(nil, nil, tt.limits).Execute("", testNow)

			if (workspace.Limits == nil) != tt.wantNil {
				t.Fatalf("Limits = %+v, wantNil = %v", workspace.Limits, tt.wantNil)
			}
			if workspace.Limits != nil && *workspace.Limits != value {
				t.Errorf("Limits = %+v, want %+v", *workspace.Limits, value)
			}
		})
	}
}

func TestWorkspaceWithoutRunningAgentsSelectsNothing(t *testing.T) {
	finished := withUsage(demoLead("lead-alice", agentsdomain.StatusFinished, testNow.Add(-time.Hour)), agentsdomain.FamilyOpus, 5)

	workspace := buildWorkspaceWith([]agentsapp.Summary{finished}, nil, nil).Execute("lead-alice", testNow)

	if workspace.SelectedID != "" || len(workspace.Agents) != 0 || !reflect.DeepEqual(workspace.Graph, Graph{}) {
		t.Fatalf("workspace = %+v, want no selection, agents or graph", workspace)
	}
	if len(workspace.Feed) != 2 {
		t.Errorf("feed length = %d, want 2 (started and finished)", len(workspace.Feed))
	}
}

func TestWorkspaceSelectionDrivesRowsAndGraph(t *testing.T) {
	lead := demoLead("lead-alice", agentsdomain.StatusRunning, testNow)
	sub := demoSub("sub-alice", lead.ID, agentsdomain.StatusRunning, testNow, testNow)

	workspace := buildWorkspaceWith([]agentsapp.Summary{lead, sub}, nil, nil).Execute("sub-alice", testNow)

	if workspace.SelectedID != "sub-alice" || !workspace.Agents[1].Selected || workspace.Agents[0].Selected {
		t.Fatalf("selection = %q, rows = %+v", workspace.SelectedID, workspace.Agents)
	}
	if workspace.Graph.LeadID != lead.ID || len(workspace.Graph.Nodes) != 1 {
		t.Fatalf("graph = %+v", workspace.Graph)
	}
}

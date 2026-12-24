package application

import (
	"errors"
	"math"
	"reflect"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

func buildWorkspaceWith(agents []agentsapp.Summary, limits LimitsReader) BuildWorkspace {
	return BuildWorkspace{
		Agents: fakeAgents{agents: agents},
		Limits: limits,
		Prices: testPrices,
	}
}

func TestWorkspaceKPIsCountOnlyRunningAgents(t *testing.T) {
	lead := withUsage(demoLead("lead-alice", agentsdomain.StatusRunning, testNow), agentsdomain.FamilyOpus, 10)
	sub := withUsage(demoSub("sub-alice", lead.ID, agentsdomain.StatusRunning, testNow, testNow), agentsdomain.FamilySonnet, 20)
	done := withUsage(demoSub("sub-done", lead.ID, agentsdomain.StatusFinished, testNow, testNow), agentsdomain.FamilyHaiku, 5)

	workspace := buildWorkspaceWith([]agentsapp.Summary{lead, sub, done}, nil).Execute("", testNow)

	want := WorkspaceKPIs{RunningAgents: 2, Leads: 1, Subagents: 1, TokensToday: 35, TopFamily: agentsdomain.FamilySonnet, TopPercent: 57}
	if workspace.KPIs != want {
		t.Fatalf("KPIs = %+v, want %+v", workspace.KPIs, want)
	}
}

func TestWorkspaceTokensTodayCountsOnlyUsageAfterMidnightForAgentSpanningDays(t *testing.T) {
	spanning := withUsage(demoLead("lead-alice", agentsdomain.StatusRunning, testNow), agentsdomain.FamilySonnet, 1000)
	spanning.UsageToday = usageOf(agentsdomain.FamilySonnet, 10)
	idle := withUsage(demoLead("lead-old", agentsdomain.StatusFinished, testNow), agentsdomain.FamilySonnet, 500)
	idle.UsageToday = nil

	workspace := buildWorkspaceWith([]agentsapp.Summary{spanning, idle}, nil).Execute("", testNow)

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

	workspace := buildWorkspaceWith([]agentsapp.Summary{lead, sub}, nil).Execute("", testNow)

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

func TestWorkspaceShowsOnlyCurrentLimits(t *testing.T) {
	five := &domain.LimitWindow{UsedPercent: 39.6, ResetsAt: testNow.Add(time.Hour)}
	passed := &domain.LimitWindow{UsedPercent: 90, ResetsAt: testNow.Add(-time.Second)}
	shown := &LimitUsage{Percent: 40, ResetsAt: five.ResetsAt, ResetsIn: time.Hour}
	tests := []struct {
		name   string
		limits LimitsReader
		want   Limits
	}{
		{"no reader", nil, Limits{}},
		{"unreadable file", fakeLimits{limits: domain.UsageLimits{FiveHour: five}, err: errors.New("invalid")}, Limits{}},
		{"reset window is hidden", fakeLimits{limits: domain.UsageLimits{FiveHour: five, SevenDay: passed}}, Limits{FiveHour: shown}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildWorkspaceWith(nil, tt.limits).Execute("", testNow).Limits

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Limits = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestWorkspaceWithoutRunningAgentsSelectsNothing(t *testing.T) {
	finished := withUsage(demoLead("lead-alice", agentsdomain.StatusFinished, testNow.Add(-time.Hour)), agentsdomain.FamilyOpus, 5)

	workspace := buildWorkspaceWith([]agentsapp.Summary{finished}, nil).Execute("lead-alice", testNow)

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

	workspace := buildWorkspaceWith([]agentsapp.Summary{lead, sub}, nil).Execute("sub-alice", testNow)

	if workspace.SelectedID != "sub-alice" || !workspace.Agents[1].Selected || workspace.Agents[0].Selected {
		t.Fatalf("selection = %q, rows = %+v", workspace.SelectedID, workspace.Agents)
	}
	if len(workspace.Graph.Leads) != 1 || workspace.Graph.Leads[0].ID != lead.ID || len(workspace.Graph.Leads[0].Subagents) != 1 {
		t.Fatalf("graph = %+v", workspace.Graph)
	}
}

func TestWorkspaceExcludesFinishedAgentOlderThanSevenDays(t *testing.T) {
	old := withUsage(demoLead("lead-old", agentsdomain.StatusFinished, testNow.Add(-10*24*time.Hour)), agentsdomain.FamilyOpus, 500)
	old.UsageToday = nil
	old.UsageWeek = nil

	ws := buildWorkspaceWith([]agentsapp.Summary{old}, nil).Execute("lead-old", testNow)

	if len(ws.Agents) != 0 || len(ws.Feed) != 0 || ws.TotalTokens != 0 || ws.SelectedID != "" {
		t.Fatalf("workspace leaked old agent: agents=%d feed=%d tokens=%d selected=%q",
			len(ws.Agents), len(ws.Feed), ws.TotalTokens, ws.SelectedID)
	}
}

func TestWorkspaceLeavesOutAgentsOlderThanItsRange(t *testing.T) {
	old := withUsage(demoLead("lead-old", agentsdomain.StatusFinished, testNow.Add(-10*24*time.Hour)), agentsdomain.FamilyOpus, 500)
	old.FirstSeen = old.LastActivity.Add(-time.Minute)
	live := withUsage(demoLead("lead-live", agentsdomain.StatusRunning, testNow), agentsdomain.FamilyOpus, 10)

	ws := buildWorkspaceWith([]agentsapp.Summary{live, old}, nil).Execute("", testNow)
	if len(ws.Agents) != 1 || ws.TotalTokens != 10 {
		t.Errorf("agents=%d tokens=%d, want only the live lead", len(ws.Agents), ws.TotalTokens)
	}

	onlyOld := buildWorkspaceWith([]agentsapp.Summary{old}, nil).Execute("lead-old", testNow)
	if onlyOld.SelectedID != "" || len(onlyOld.Feed) != 0 || onlyOld.TotalTokens != 0 {
		t.Errorf("old lead still shown: %+v", onlyOld)
	}
}

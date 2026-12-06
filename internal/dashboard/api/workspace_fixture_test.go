package api

import (
	"net/http"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
)

const wsXSSPayload = "<img src=x onerror=alert(1)>"

type fakeWorkspace struct {
	ws     application.Workspace
	gotID  string
	gotNow time.Time
	calls  int
}

func (f *fakeWorkspace) Execute(selectedID string, now time.Time) application.Workspace {
	f.calls++
	f.gotID = selectedID
	f.gotNow = now
	return withSelection(f.ws, selectedID)
}

func withSelection(ws application.Workspace, selectedID string) application.Workspace {
	ws.SelectedID = selectedID
	agents := make([]application.WorkspaceAgent, 0, len(ws.Agents))
	for _, agent := range ws.Agents {
		agent.Selected = selectedID != "" && agent.ID == selectedID
		agents = append(agents, agent)
	}
	ws.Agents = agents
	return ws
}

func richWorkspace() application.Workspace {
	return application.Workspace{
		QgateConnected: true,
		KPIs: application.WorkspaceKPIs{
			RunningAgents: 8,
			Leads:         1,
			Subagents:     5,
			QgateRuns:     2,
			TokensToday:   73200,
			TopFamily:     "opus",
			TopPercent:    68,
		},
		Agents: []application.WorkspaceAgent{
			{ID: "agent-1", Team: "qa", Type: "tdd-guide", Family: "haiku", Task: "Verify feature A", Tokens: 3100, Selected: true},
			{ID: "agent-2", Team: "qa", Type: wsXSSPayload, Family: "opus", Task: wsXSSPayload, Tokens: 12400},
		},
		Graph: application.Graph{
			LeadID:     "lead-1",
			LeadFamily: "opus",
			Nodes: []application.GraphNode{
				{ID: "agent-1", Team: "qa", Type: "tdd-guide", Family: "haiku"},
				{ID: "agent-2", Team: "dev", Type: wsXSSPayload, Family: "sonnet"},
				{ID: "agent-3", Team: "design", Type: "ui-designer", Family: "sonnet"},
				{ID: "agent-4", Team: "ba", Type: "planner", Family: "opus"},
			},
		},
		Feed: []application.FeedEntry{
			{At: testNow, Team: "dev", Kind: application.FeedStarted, Text: "TM-18"},
			{At: testNow, Team: "qa", Kind: application.FeedFinished, Text: "7 test PASS"},
		},
		Models: []application.ModelUsage{
			{Family: "opus", Tokens: 50000, Agents: 2, Percent: 68, Cost: 1.9},
			{Family: "haiku", Tokens: 8700, Agents: 1, Percent: 12, Cost: 0.06},
		},
		TotalTokens: 73200,
		TotalCost:   2.17,
		Limits: &application.Limits{
			FiveHourPercent: 64,
			FiveHourResets:  100 * time.Minute,
			SevenDayPercent: 38,
			SevenDayResets:  testNow,
		},
	}
}

func newWorkspaceTestHandler(t *testing.T, usecase WorkspaceUseCase) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	RegisterWorkspace(mux, WorkspaceDeps{
		Workspace: usecase,
		Renderer:  mustRenderer(t),
		Bundle:    mustBundle(t),
		Now:       func() time.Time { return testNow },
	})
	return mux
}

func getWorkspace(t *testing.T, usecase WorkspaceUseCase, target string) string {
	t.Helper()
	rec := get(t, newWorkspaceTestHandler(t, usecase), target, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	return rec.Body.String()
}

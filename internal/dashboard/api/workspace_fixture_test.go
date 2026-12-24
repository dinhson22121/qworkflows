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
		KPIs: application.WorkspaceKPIs{
			RunningAgents: 8,
			Leads:         1,
			Subagents:     5,
			TokensToday:   73200,
			TopFamily:     "opus",
			TopPercent:    68,
		},
		Agents: []application.WorkspaceAgent{
			{ID: "agent-1", Type: "tdd-guide", Family: "haiku", Task: "Verify feature A", Tokens: 3100, Selected: true},
			{ID: "agent-2", Type: wsXSSPayload, Family: "opus", Task: wsXSSPayload, Tokens: 12400},
		},
		Graph: application.Graph{
			Leads: []application.GraphLead{{
				ID:         "lead-1",
				Type:       "lead",
				Family:     "opus",
				Model:      "claude-opus-4-6",
				Activity:   application.Activity{Kind: "thinking"},
				Tokens:     900,
				Delegating: true,
				Subagents: []application.GraphNode{
					{ID: "agent-1", Type: "tdd-guide", Family: "haiku", Model: "claude-haiku-4-5", Running: true, Activity: application.Activity{Kind: "testing"}},
					{ID: "agent-2", Type: wsXSSPayload, Family: "sonnet", Model: "claude-sonnet-5"},
					{ID: "agent-3", Type: "ui-designer", Family: "sonnet", Model: "claude-sonnet-5", Running: true, Activity: application.Activity{Kind: "editing"}},
				},
			}},
		},
		Companion: application.Companion{State: application.CompanionBusy, Situation: application.SituationWorking, Agent: application.WorkspaceAgent{ID: "agent-1", Type: "tdd-guide", Family: "haiku", Model: "claude-haiku-4-5", Activity: application.Activity{Kind: "testing"}}},
		Console: []application.ConsoleLine{
			{At: testNow, Type: "tdd-guide", Kind: "testing", Detail: "go test ./..."},
		},
		Feed: []application.FeedEntry{
			{At: testNow, Type: "general-purpose", Kind: application.FeedStarted, Text: "TM-18"},
			{At: testNow, Type: "code-reviewer", Kind: application.FeedFinished, Text: "7 test PASS"},
		},
		Models: []application.ModelUsage{
			{Family: "opus", Tokens: 50000, Agents: 2, Percent: 68, Cost: 1.9},
			{Family: "haiku", Tokens: 8700, Agents: 1, Percent: 12, Cost: 0.06},
		},
		TotalTokens: 73200,
		TotalCost:   2.17,
		Limits: application.Limits{
			FiveHour: &application.LimitUsage{Percent: 64, ResetsIn: 100 * time.Minute},
			SevenDay: &application.LimitUsage{Percent: 38, ResetsAt: testNow},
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

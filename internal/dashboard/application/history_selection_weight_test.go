package application

import (
	"testing"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

func TestBuildHistoryDescribesModelsOnlyForTheSelection(t *testing.T) {
	agents := make([]agentsapp.Summary, 0, 4)
	for _, spec := range [][2]string{{"lead-1", ""}, {"sub-1", "lead-1"}, {"lead-2", ""}, {"sub-2", "lead-2"}} {
		a := runningAgent(spec[0], "qa")
		a.ParentID = spec[1]
		a.Model = "claude-sonnet-5-5"
		a.Tokens = agentsapp.TokenUsage{Input: 100}
		agents = append(agents, a)
	}
	uc := BuildHistory{Agents: fakeAgents{agents: agents}, Prices: domain.APIListPrices()}

	one := uc.Execute(HistoryFilter{Selected: "sub-1"}, testNow)
	group := uc.Execute(HistoryFilter{Selected: "group:session|lead-2"}, testNow)

	if len(one.Selected.Agent.ModelBreakdown) != 1 {
		t.Fatalf("selected agent breakdown = %+v", one.Selected.Agent.ModelBreakdown)
	}
	if len(group.Selected.Group.ModelBreakdown) != 1 || len(group.Selected.Group.Agents[1].ModelBreakdown) != 1 {
		t.Fatalf("selected group breakdown = %+v", group.Selected.Group)
	}
	for _, page := range []HistoryPage{one, group} {
		for _, g := range page.Groups {
			for _, a := range g.Agents {
				if g.ID != group.Selected.Group.ID && a.ModelBreakdown != nil {
					t.Fatalf("unselected agent %s has a breakdown", a.ID)
				}
			}
		}
	}
}

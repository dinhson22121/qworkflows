package application

import (
	"testing"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

func TestUsageWithoutAModelNameFallsBackToTheAgentModelEverywhere(t *testing.T) {
	agent := runningAgent("lead-u", "lead")
	agent.Kind = agentsapp.KindLead
	agent.Model = "custom-unpriced-v1"
	agent.Tokens = agentsapp.TokenUsage{Input: 1000}
	agent.Usage = map[agentsapp.UsageRate]agentsapp.TokenUsage{{}: {Input: 1000}}

	page := BuildHistory{
		Agents: fakeAgents{agents: []agentsapp.Summary{agent}},
		Prices: domain.APIListPrices(),
	}.Execute(HistoryFilter{}, testNow)

	group := page.Groups[0]
	if !group.Unpriced || !page.Selected.Agent.ModelBreakdown[0].Unpriced {
		t.Fatalf("group unpriced = %v, breakdown unpriced = %v", group.Unpriced, page.Selected.Agent.ModelBreakdown[0].Unpriced)
	}
}

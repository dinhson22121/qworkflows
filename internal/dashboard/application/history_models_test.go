package application

import (
	"math"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

func TestBuildHistoryModelBreakdownMultiModelAndUnpriced(t *testing.T) {
	lead := runningAgent("lead-m", "lead")
	lead.Kind = agentsapp.KindLead
	lead.Project = "qworkflows"
	lead.Cwd = "/Users/dev/Projects/qworkflows"
	lead.Branch = "feat/QES-157-history"
	lead.Description = "QES-157 build inspector details"
	lead.FirstSeen = testNow.Add(-2 * time.Hour)
	lead.LastActivity = testNow.Add(-2 * time.Minute)
	lead.Duration = 40 * time.Minute
	lead.Model = "claude-opus-5-6"
	lead.ModelFamily = "opus"
	lead.Usage = map[agentsapp.UsageRate]agentsapp.TokenUsage{
		{Model: "claude-opus-5-6"}:   {Input: 300_000, Output: 100_000},
		{Model: "claude-sonnet-5-5"}: {Input: 200_000, Output: 50_000},
	}
	lead.Tokens = agentsapp.TokenUsage{Input: 500_000, Output: 150_000}

	sub := runningAgent("sub-m", "qa")
	sub.Kind = agentsapp.KindSubagent
	sub.ParentID = "lead-m"
	sub.Project = "qworkflows"
	sub.Cwd = "/Users/dev/Projects/qworkflows-sub"
	sub.Branch = "feat/QES-157-history"
	sub.Description = "run checks"
	sub.FirstSeen = testNow.Add(-1 * time.Hour)
	sub.LastActivity = testNow.Add(-1 * time.Minute)
	sub.Duration = 29 * time.Minute
	sub.Model = "gemini-4-neon"
	sub.ModelFamily = "gemini"
	sub.Usage = map[agentsapp.UsageRate]agentsapp.TokenUsage{
		{Model: "gemini-4-neon"}:     {Input: 100_000, Output: 50_000},
		{Model: "claude-sonnet-5-5"}: {Input: 150_000, Output: 50_000},
	}
	sub.Tokens = agentsapp.TokenUsage{Input: 250_000, Output: 100_000}

	uc := BuildHistory{
		Agents: fakeAgents{agents: []agentsapp.Summary{sub, lead}},
		Prices: domain.APIListPrices(),
	}
	page := uc.Execute(HistoryFilter{}, testNow)
	if len(page.Groups) != 1 {
		t.Fatalf("groups = %d, want 1", len(page.Groups))
	}
	g := page.Selected.Group

	if g.WorkingDuration != 69*time.Minute {
		t.Fatalf("WorkingDuration = %v, want 69m", g.WorkingDuration)
	}
	if g.Cwd != "/Users/dev/Projects/qworkflows" {
		t.Fatalf("Cwd = %q, want lead cwd", g.Cwd)
	}
	if g.Description != "QES-157 build inspector details" {
		t.Fatalf("Description = %q", g.Description)
	}
	if len(g.ModelBreakdown) != 3 {
		t.Fatalf("ModelBreakdown len = %d, want 3: %+v", len(g.ModelBreakdown), g.ModelBreakdown)
	}

	var sumTokens int64
	var sumCost float64
	var sumPct int
	unpricedSeen := false
	for _, share := range g.ModelBreakdown {
		sumTokens += share.Tokens
		sumCost += share.Cost
		sumPct += share.Percent
		if share.Model == "gemini-4-neon" {
			if !share.Unpriced {
				t.Errorf("expected gemini-4-neon to be unpriced")
			}
			unpricedSeen = true
		} else if share.Unpriced {
			t.Errorf("expected %s to be priced", share.Model)
		}
	}
	if sumTokens != g.Tokens.Total {
		t.Errorf("sum model tokens = %d, want %d", sumTokens, g.Tokens.Total)
	}
	if math.Abs(sumCost-g.Cost) > 1e-9 {
		t.Errorf("sum model cost = %v, want %v", sumCost, g.Cost)
	}
	if sumPct != 100 {
		t.Errorf("sum model percents = %d, want 100 (%+v)", sumPct, g.ModelBreakdown)
	}
	if !unpricedSeen {
		t.Errorf("gemini-4-neon missing from breakdown")
	}

	leadAgent := g.Agents[0]
	if len(leadAgent.ModelBreakdown) != 2 {
		t.Fatalf("lead ModelBreakdown len = %d, want 2", len(leadAgent.ModelBreakdown))
	}
	if leadAgent.ModelBreakdown[0].Tokens+leadAgent.ModelBreakdown[1].Tokens != leadAgent.Tokens.Total {
		t.Errorf("lead breakdown tokens mismatch: %+v vs %d", leadAgent.ModelBreakdown, leadAgent.Tokens.Total)
	}
}

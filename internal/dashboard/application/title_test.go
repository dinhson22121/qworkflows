package application

import (
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

func TestATitleSitsBetweenDescriptionAndBranchAndNeverGroups(t *testing.T) {
	for want, summary := range map[string]agentsapp.Summary{
		"described": {Description: "described", Title: "titled", Branch: "feat/x", Project: "shop"},
		"titled":    {Title: "titled", Branch: "feat/x", Project: "shop"},
		"feat/x":    {Branch: "feat/x", Project: "shop"},
		"shop":      {Project: "shop"},
	} {
		if got := agentTask(summary); got != want {
			t.Errorf("task = %q, want %q", got, want)
		}
	}
}

func TestHistoryRowsKeepTheirIdsWhileTheTitleChanges(t *testing.T) {
	lead := agentsapp.Summary{ID: "s1", Kind: agentsapp.KindLead, Branch: "feat/SHOP-1", Project: "shop", Title: "QES-9 round money", LastActivity: time.Now()}
	page := func() HistoryPage {
		return BuildHistory{Agents: fakeAgents{agents: []agentsapp.Summary{lead}}, Prices: testPrices}.Execute(HistoryFilter{}, time.Now())
	}
	before := page().Groups[0]
	lead.Title = "something newer"
	after := page().Groups[0]

	if before.ID != after.ID || before.Key != after.Key || before.Ticket != "SHOP-1" {
		t.Fatalf("group moved: %+v -> %+v", before, after)
	}
	if before.Task != "SHOP-1 QES-9 round money" || after.Task != "SHOP-1 something newer" {
		t.Fatalf("tasks = %q, %q", before.Task, after.Task)
	}
}

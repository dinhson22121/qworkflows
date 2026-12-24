package application

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

func branchless(id, cwd string) agentsapp.Summary {
	agent := withUsage(leadAgent(id), "sonnet", 1)
	agent.Cwd = cwd
	return agent
}

func subagentOf(lead agentsapp.Summary, id string) agentsapp.Summary {
	sub := withUsage(runningAgent(id, "dev"), "haiku", 1)
	sub.ParentID = lead.ID
	sub.Cwd = lead.Cwd + "/sub"
	sub.Project = "sub"
	return sub
}

func workOf(agents []agentsapp.Summary, inspector BranchInspector) []WorkCard {
	ctx := context.Background()
	return claudeWorkCards(ctx, inspector, testPrices, withCurrentBranches(ctx, inspector, agents))
}

func TestSessionsWithoutABranchGetTheirOwnCardsNamedAfterTheProject(t *testing.T) {
	one, two := branchless("one", "/w/app"), branchless("two", "/w/app")

	cards := workOf([]agentsapp.Summary{one, subagentOf(one, "s1"), two}, &fakeInspector{})

	if len(cards) != 2 {
		t.Fatalf("cards = %d, want 2", len(cards))
	}
	if cards[0].AgentCount+cards[1].AgentCount != 3 || cards[0].AgentCount == 3 {
		t.Errorf("agent counts = %d and %d, want the subagent with its lead", cards[0].AgentCount, cards[1].AgentCount)
	}
	for _, card := range cards {
		if card.Key != "thiepmoi" || card.Title != "thiepmoi" || card.Branch != "" {
			t.Errorf("card = %q %q %q, want the project name and no branch", card.Key, card.Title, card.Branch)
		}
	}
}

func TestSiblingsOfAMissingLeadShareOneCard(t *testing.T) {
	gone := branchless("gone", "/w/app")

	cards := workOf([]agentsapp.Summary{subagentOf(gone, "s1"), subagentOf(gone, "s2")}, &fakeInspector{})

	if len(cards) != 1 || cards[0].AgentCount != 2 {
		t.Fatalf("cards = %+v, want one card with both subagents", cards)
	}
}

func TestRunningAgentGetsTheBranchCheckedOutInItsFolder(t *testing.T) {
	inspector := &fakeInspector{current: map[string]string{"/w/app": "feat/TM-5-x"}}
	known := branchless("known", "/w/other")
	known.Branch = "feat/TM-5-x"

	cards := workOf([]agentsapp.Summary{branchless("one", "/w/app"), branchless("two", "/w/app"), known}, inspector)

	if len(cards) != 1 || cards[0].Key != "TM-5" || cards[0].AgentCount != 3 {
		t.Fatalf("cards = %+v, want one TM-5 card", cards)
	}
	if !reflect.DeepEqual(inspector.lookups, []string{"/w/app"}) {
		t.Errorf("lookups = %v, want one per folder and none for a known branch", inspector.lookups)
	}
}

func TestFinishedLeadSharesTheBranchOfItsRunningSubagent(t *testing.T) {
	lead := finishedAgent(branchless("lead", "/w/app"), testNow.Add(-time.Hour))
	inspector := &fakeInspector{current: map[string]string{"/w/app": "main"}}

	cards := workOf([]agentsapp.Summary{lead, subagentOf(lead, "s1")}, inspector)

	if len(cards) != 1 || cards[0].Branch != "main" || cards[0].AgentCount != 2 {
		t.Fatalf("cards = %+v, want lead and subagent on main", cards)
	}
}

func TestFinishedAgentsAreNotLookedUp(t *testing.T) {
	inspector := &fakeInspector{}

	withCurrentBranches(context.Background(), inspector, []agentsapp.Summary{finishedAgent(branchless("old", "/w/app"), testNow)})

	if len(inspector.lookups) != 0 {
		t.Errorf("lookups = %v, want none", inspector.lookups)
	}
}

func TestSandboxAgentsAreNotLookedUpAndKeepTheirOwnCards(t *testing.T) {
	one, two := branchless("one", "/w/app"), branchless("two", "/w/app")
	one.Sandbox, two.Sandbox = "box", "box"
	inspector := &fakeInspector{current: map[string]string{"/w/app": "main"}}

	cards := workOf([]agentsapp.Summary{one, two}, inspector)

	if len(cards) != 2 || !slices.Equal(cards[0].Sources, []string{"box"}) || len(inspector.lookups) != 0 {
		t.Errorf("cards = %+v, lookups = %v", cards, inspector.lookups)
	}
}

func TestBranchLookupsAreCappedAndLeaveTheInputAlone(t *testing.T) {
	agents := make([]agentsapp.Summary, 0, maxBranchLookups+3)
	current := map[string]string{}
	for i := range maxBranchLookups + 3 {
		cwd := fmt.Sprintf("/w/%d", i)
		current[cwd] = "main"
		agents = append(agents, branchless(fmt.Sprintf("a%d", i), cwd))
	}
	inspector := &fakeInspector{current: current}

	resolved := withCurrentBranches(context.Background(), inspector, agents)

	if len(inspector.lookups) != maxBranchLookups {
		t.Errorf("lookups = %d, want %d", len(inspector.lookups), maxBranchLookups)
	}
	if resolved[0].Branch != "main" || agents[0].Branch != "" {
		t.Errorf("resolved = %q, input = %q", resolved[0].Branch, agents[0].Branch)
	}
}

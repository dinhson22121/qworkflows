package application

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

func parentWithSubagent() []agentsapp.Summary {
	lead := withUsage(leadAgent("L"), "sonnet", 100)
	lead.Branch = "TM-5-feature"
	lead.Cwd = "/w/lead"
	sub := withUsage(finishedAgent(runningAgent("S1", "dev"), testNow.Add(-time.Hour)), "haiku", 50)
	sub.ParentID = "L"
	sub.Branch = ""
	sub.Cwd = "/w/sub"
	other := withUsage(runningAgent("X", "qa"), "opus", 0)
	other.Project = "other-project"
	other.Branch = "TM-9-z"
	other.LastActivity = testNow.Add(time.Minute)
	stale := finishedAgent(runningAgent("Y", "dev"), testNow.Add(-2*time.Hour))
	stale.Branch = "TM-6-other"
	return []agentsapp.Summary{lead, sub, other, stale}
}

func TestWorkGroupsInheritParentBranchAndIncludeFinishedSubagents(t *testing.T) {
	inspector := &fakeInspector{statuses: map[string]BranchStatus{"TM-5-feature": {PRNumber: 12, CI: CIPassing}}}
	work := workOf(parentWithSubagent(), inspector)

	if len(work) != 2 {
		t.Fatalf("work cards = %d, want 2 (stale group excluded)", len(work))
	}
	first, card := work[0], work[1]
	if first.Key != "TM-9" || card.Key != "TM-5" {
		t.Fatalf("card order keys = %q, %q", first.Key, card.Key)
	}
	if card.AgentCount != 2 || card.Tokens != 150 || card.Project != "thiepmoi" {
		t.Errorf("grouped card = %+v", card)
	}
	if card.Title != "TM-5-feature" || card.Branch != "TM-5-feature" || !card.Running {
		t.Errorf("card identity = %+v", card)
	}
	if card.PRNumber != 12 || card.Place != placeDirectory || card.Path != "/w/lead" {
		t.Errorf("card branch status = %+v", card)
	}
	if len(card.Roles) != 2 || !card.Roles[0].IsLead || card.Roles[1].AgentType != "dev-agent" {
		t.Errorf("roles = %+v, want lead then dev", card.Roles)
	}
	if !reflect.DeepEqual(inspector.calls, []string{"|TM-9-z", "/w/lead|TM-5-feature"}) {
		t.Errorf("inspector calls = %v", inspector.calls)
	}
}

func TestWorkCardKeyFallsBackToBranchThenProject(t *testing.T) {
	noTicket := withUsage(runningAgent("N", "dev"), "sonnet", 1)
	noTicket.Branch = "main"
	noBranch := withUsage(runningAgent("P", "dev"), "sonnet", 1)
	noBranch.Branch = ""
	noBranch.Project = "solo"

	work := workOf([]agentsapp.Summary{noTicket, noBranch}, &fakeInspector{})

	keys := []string{work[0].Key, work[1].Key}
	if !reflect.DeepEqual(keys, []string{"main", "solo"}) {
		t.Errorf("keys = %v, want [main solo]", keys)
	}
	if work[1].Title != "solo" {
		t.Errorf("title = %q, want project fallback", work[1].Title)
	}
}

func TestWorkCardWorktreePlacementAndPath(t *testing.T) {
	agent := withUsage(runningAgent("W", "dev"), "sonnet", 1)
	agent.Branch = "TM-5-x"
	agent.Cwd = "/repo/sub"
	inspector := &fakeInspector{statuses: map[string]BranchStatus{"TM-5-x": {Worktree: true, WorktreePath: "/wt/TM-5", CI: CIUnknown}}}

	work := workOf([]agentsapp.Summary{agent}, inspector)

	card := work[0]
	if card.Place != placeWorktree || card.Path != "/wt/TM-5" {
		t.Errorf("place/path = %q/%q", card.Place, card.Path)
	}
}

func TestWorkCardsInspectorCalledAtMostTenTimes(t *testing.T) {
	agents := make([]agentsapp.Summary, 0, 12)
	for index := range 12 {
		agent := withUsage(runningAgent(string(rune('a'+index)), "dev"), "sonnet", 1)
		agent.Branch = fmt.Sprintf("TM-%d", index+1)
		agent.LastActivity = testNow.Add(-time.Duration(index) * time.Minute)
		agents = append(agents, agent)
	}
	inspector := &fakeInspector{}

	work := workOf(agents, inspector)

	if len(inspector.calls) != maxInspectedCards {
		t.Errorf("inspector calls = %d, want %d", len(inspector.calls), maxInspectedCards)
	}
	last := work[len(work)-1]
	if last.PRNumber != 0 || last.Stages[1].State != StageTodo {
		t.Errorf("uninspected card = %+v", last)
	}
}

func TestWorkCardSegmentsAndCostFromFamilies(t *testing.T) {
	agent := withUsage(runningAgent("M", "dev"), "opus", 1_000_000)
	agent.Usage[rateOf("sonnet")] = withUsage(runningAgent("T", "dev"), "sonnet", 1_000_000).Tokens
	agent.Tokens = agent.Tokens.Add(agent.Usage[rateOf("sonnet")])

	work := workOf([]agentsapp.Summary{agent}, &fakeInspector{})

	card := work[0]
	if len(card.Segments) != 2 || card.Segments[0].Family != "opus" || card.Segments[0].Percent != 50 {
		t.Errorf("segments = %+v", card.Segments)
	}
	if card.Cost != 18 {
		t.Errorf("card cost = %v, want 18", card.Cost)
	}
}

func TestSandboxCardsDoNotUseTheInspectionBudget(t *testing.T) {
	agents := make([]agentsapp.Summary, 0, 2*maxInspectedCards)
	for index := range 2 * maxInspectedCards {
		agent := leadAgent(fmt.Sprintf("a%d", index))
		agent.Branch = fmt.Sprintf("TM-%d", index+1)
		agent.LastActivity = testNow.Add(-time.Duration(index) * time.Second)
		if index < maxInspectedCards {
			agent.Sandbox = "box"
		}
		agents = append(agents, agent)
	}
	inspector := &fakeInspector{}

	workOf(agents, inspector)

	if len(inspector.calls) != maxInspectedCards {
		t.Errorf("inspector calls = %d, want %d host cards", len(inspector.calls), maxInspectedCards)
	}
}

func TestSandboxWorkHasItsOwnCardAndIsNotInspected(t *testing.T) {
	host := leadAgent("host")
	host.Branch = "feat/QES-1-demo"
	boxed := leadAgent("boxed")
	boxed.Branch, boxed.Sandbox = host.Branch, "box-1"
	inspector := &fakeInspector{}

	work := workOf([]agentsapp.Summary{host, boxed}, inspector)

	if len(work) != 2 || len(inspector.calls) != 1 {
		t.Fatalf("cards = %d, inspector calls = %v; want 2 cards and only the host inspected", len(work), inspector.calls)
	}
	if !slices.Equal(work[0].Sources, []string{SourceClaudeCode}) || !slices.Equal(work[1].Sources, []string{"box-1"}) {
		t.Errorf("sources = %v, %v", work[0].Sources, work[1].Sources)
	}
}

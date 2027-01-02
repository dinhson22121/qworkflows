package application

import (
	"reflect"
	"strconv"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
)

func leadIDs(graph Graph) []string {
	ids := make([]string, 0, len(graph.Leads))
	for _, lead := range graph.Leads {
		ids = append(ids, lead.ID)
	}
	return ids
}

func subIDs(lead GraphLead) []string {
	ids := make([]string, 0, len(lead.Subagents))
	for _, node := range lead.Subagents {
		ids = append(ids, node.ID)
	}
	return ids
}

func buildGraphFrom(all []agentsapp.Summary) Graph {
	return buildGraph(all, filterAgents(all, isGraphLead), testNow)
}

func TestBuildGraphListsRunningLeadsMostRecentFirst(t *testing.T) {
	older := demoLead("lead-old", agentsdomain.StatusRunning, testNow.Add(-time.Minute))
	latest := demoLead("lead-new", agentsdomain.StatusRunning, testNow)
	finished := demoLead("lead-done", agentsdomain.StatusFinished, testNow)

	graph := buildGraphFrom([]agentsapp.Summary{older, latest, finished})

	if want := []string{"lead-new", "lead-old"}; !reflect.DeepEqual(leadIDs(graph), want) {
		t.Fatalf("leads = %v, want %v", leadIDs(graph), want)
	}
}

func TestBuildGraphAttachesSubagentsOnlyToTheirLead(t *testing.T) {
	alice := demoLead("lead-alice", agentsdomain.StatusRunning, testNow)
	bob := demoLead("lead-bob", agentsdomain.StatusRunning, testNow.Add(-time.Minute))
	all := []agentsapp.Summary{
		alice, bob,
		demoSub("sub-a", alice.ID, agentsdomain.StatusRunning, testNow, testNow),
		demoSub("sub-b", bob.ID, agentsdomain.StatusFinished, testNow.Add(-time.Minute), testNow.Add(-graphWindow/2)),
		demoSub("sub-orphan", "lead-gone", agentsdomain.StatusRunning, testNow, testNow),
	}

	graph := buildGraphFrom(all)

	if got := subIDs(graph.Leads[0]); !reflect.DeepEqual(got, []string{"sub-a"}) {
		t.Errorf("alice subagents = %v", got)
	}
	if got := subIDs(graph.Leads[1]); !reflect.DeepEqual(got, []string{"sub-b"}) {
		t.Errorf("bob subagents = %v", got)
	}
	if graph.Leads[0].Delegating != true || graph.Leads[1].Delegating != false {
		t.Errorf("delegating flags = %v, %v", graph.Leads[0].Delegating, graph.Leads[1].Delegating)
	}
}

func TestBuildGraphSubagentWithoutRunningLeadIsNotShown(t *testing.T) {
	finished := demoLead("lead-done", agentsdomain.StatusFinished, testNow.Add(-time.Hour))
	orphan := demoSub("sub-orphan", finished.ID, agentsdomain.StatusRunning, testNow, testNow)

	graph := buildGraphFrom([]agentsapp.Summary{finished, orphan})

	if !reflect.DeepEqual(graph, Graph{}) {
		t.Fatalf("graph = %+v, want empty", graph)
	}
}

func TestBuildGraphSubagentWindowKeepsRecentFinished(t *testing.T) {
	lead := demoLead("lead-alice", agentsdomain.StatusRunning, testNow)
	recent := testNow.Add(-graphWindow + time.Second)
	stale := testNow.Add(-graphWindow - time.Second)
	all := []agentsapp.Summary{
		lead,
		demoSub("sub-b", lead.ID, agentsdomain.StatusRunning, testNow.Add(-2*time.Minute), testNow),
		demoSub("sub-a", lead.ID, agentsdomain.StatusRunning, testNow.Add(-2*time.Minute), testNow),
		demoSub("sub-first", lead.ID, agentsdomain.StatusRunning, testNow.Add(-5*time.Minute), testNow),
		demoSub("sub-recent", lead.ID, agentsdomain.StatusFinished, testNow.Add(-9*time.Minute), recent),
		demoSub("sub-stale", lead.ID, agentsdomain.StatusFinished, testNow.Add(-9*time.Minute), stale),
	}

	graph := buildGraphFrom(all)

	want := []string{"sub-first", "sub-a", "sub-b", "sub-recent"}
	if got := subIDs(graph.Leads[0]); !reflect.DeepEqual(got, want) {
		t.Fatalf("subagents = %v, want %v", got, want)
	}
	if graph.HiddenSubagents != 0 {
		t.Errorf("HiddenSubagents = %d, want 0: stale finished agents leave the window, they are not hidden", graph.HiddenSubagents)
	}
}

func TestBuildGraphCapsSubagentsAndCountsHidden(t *testing.T) {
	lead := demoLead("lead-alice", agentsdomain.StatusRunning, testNow)
	all := []agentsapp.Summary{lead}
	for index := range maxGraphNodes + 3 {
		id := "sub-" + strconv.Itoa(index)
		all = append(all, demoSub(id, lead.ID, agentsdomain.StatusRunning, testNow.Add(time.Duration(index)*time.Second), testNow))
	}

	graph := buildGraphFrom(all)

	if got := len(graph.Leads[0].Subagents); got != maxGraphNodes {
		t.Fatalf("subagent count = %d, want %d", got, maxGraphNodes)
	}
	if graph.HiddenSubagents != 3 {
		t.Errorf("HiddenSubagents = %d, want 3", graph.HiddenSubagents)
	}
	if first := graph.Leads[0].Subagents[0]; first.ID != "sub-0" || first.Family != agentsdomain.FamilySonnet || first.Type != "dev-agent" {
		t.Errorf("first node = %+v", first)
	}
}

func TestBuildGraphCapKeepsRunningAndMostRecentSubagents(t *testing.T) {
	lead := demoLead("lead-alice", agentsdomain.StatusRunning, testNow)
	all := []agentsapp.Summary{lead}
	for index := range maxGraphNodes {
		id := "old-" + strconv.Itoa(index)
		first := testNow.Add(-time.Duration(60-index) * time.Second)
		all = append(all, demoSub(id, lead.ID, agentsdomain.StatusFinished, first, testNow.Add(-graphWindow/2)))
	}
	all = append(all,
		demoSub("late-running", lead.ID, agentsdomain.StatusRunning, testNow, testNow),
		demoSub("late-finished", lead.ID, agentsdomain.StatusFinished, testNow, testNow.Add(-time.Second)),
	)

	ids := subIDs(buildGraphFrom(all).Leads[0])

	if len(ids) != maxGraphNodes || ids[0] != "late-running" || ids[1] != "late-finished" {
		t.Fatalf("node ids = %v, want running then most recent first", ids)
	}
}

func TestBuildGraphCapsLeadsAndCountsHiddenLeads(t *testing.T) {
	var all []agentsapp.Summary
	for index := range maxGraphLeads + 2 {
		all = append(all, demoLead("lead-"+strconv.Itoa(index), agentsdomain.StatusRunning, testNow.Add(-time.Duration(index)*time.Minute)))
	}

	graph := buildGraphFrom(all)

	if len(graph.Leads) != maxGraphLeads || graph.HiddenLeads != 2 {
		t.Fatalf("leads = %d, hidden = %d", len(graph.Leads), graph.HiddenLeads)
	}
}

func TestBuildGraphEmptyWithoutRunningLead(t *testing.T) {
	if graph := buildGraph(nil, nil, testNow); !reflect.DeepEqual(graph, Graph{}) {
		t.Fatalf("graph = %+v, want empty", graph)
	}
}

func TestBuildGraphKeepsTheOrderOfRunningSubagentsWhateverTheyDo(t *testing.T) {
	order := func(activity ...int) []string {
		lead := demoLead("lead-alice", agentsdomain.StatusRunning, testNow)
		all := []agentsapp.Summary{lead}
		for index, seconds := range activity {
			first := testNow.Add(time.Duration(index) * time.Second)
			all = append(all, demoSub("sub-"+strconv.Itoa(index), lead.ID, agentsdomain.StatusRunning, first, testNow.Add(time.Duration(seconds)*time.Second)))
		}
		return subIDs(buildGraphFrom(all).Leads[0])
	}

	before, after := order(10, 20, 30), order(50, 20, 40, 60)

	if !reflect.DeepEqual(after[:3], before) || after[3] != "sub-3" {
		t.Fatalf("before %v, after %v", before, after)
	}
}

func TestBuildGraphCarriesTheTaskOfLeadAndSubagents(t *testing.T) {
	lead := demoLead("lead-alice", agentsdomain.StatusRunning, testNow)
	lead.Description = "Fix the coupon rounding"
	child := demoSub("sub-a", lead.ID, agentsdomain.StatusRunning, testNow, testNow)
	child.Description = "Run the cart tests"

	graph := buildGraphFrom([]agentsapp.Summary{lead, child})

	if got := graph.Leads[0].Task; got != "Fix the coupon rounding" {
		t.Errorf("lead task = %q", got)
	}
	if got := graph.Leads[0].Subagents[0].Task; got != "Run the cart tests" {
		t.Errorf("subagent task = %q", got)
	}
}

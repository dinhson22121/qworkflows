package application

import (
	"reflect"
	"strconv"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
)

func nodeIDs(nodes []GraphNode) []string {
	ids := make([]string, 0, len(nodes))
	for _, node := range nodes {
		ids = append(ids, node.ID)
	}
	return ids
}

func TestBuildGraphCentreRules(t *testing.T) {
	leadRunning := demoLead("lead-alice", agentsdomain.StatusRunning, testNow)
	leadOlder := demoLead("lead-old", agentsdomain.StatusRunning, testNow.Add(-time.Minute))
	leadFinished := demoLead("lead-done", agentsdomain.StatusFinished, testNow.Add(-time.Hour))
	subOfFinished := demoSub("sub-done", "lead-done", agentsdomain.StatusRunning, testNow, testNow)
	orphan := demoSub("sub-orphan", "lead-gone", agentsdomain.StatusRunning, testNow, testNow)
	all := []agentsapp.Summary{leadRunning, leadOlder, leadFinished, subOfFinished, orphan}
	running := filterAgents(all, isRunning)
	tests := []struct {
		name     string
		selected agentsapp.Summary
		wantLead string
	}{
		{"selected lead is the centre", leadOlder, "lead-old"},
		{"subagent centres on its parent even when parent finished", subOfFinished, "lead-done"},
		{"subagent without parent centres on most recent running lead", orphan, "lead-alice"},
		{"empty selection gives empty graph", agentsapp.Summary{}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			graph := buildGraph(all, running, tt.selected, testNow)

			if graph.LeadID != tt.wantLead {
				t.Fatalf("LeadID = %q, want %q", graph.LeadID, tt.wantLead)
			}
		})
	}
}

func TestBuildGraphSubagentWithoutAnyRunningLeadIsEmpty(t *testing.T) {
	finishedLead := demoLead("lead-done", agentsdomain.StatusFinished, testNow.Add(-time.Hour))
	orphan := demoSub("sub-orphan", "lead-gone", agentsdomain.StatusRunning, testNow, testNow)
	all := []agentsapp.Summary{finishedLead, orphan}

	graph := buildGraph(all, filterAgents(all, isRunning), orphan, testNow)

	if !reflect.DeepEqual(graph, Graph{}) {
		t.Fatalf("graph = %+v, want empty", graph)
	}
}

func TestBuildGraphNodesFilterByWindowAndOrder(t *testing.T) {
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
		demoSub("sub-other", "lead-other", agentsdomain.StatusRunning, testNow, testNow),
	}

	graph := buildGraph(all, filterAgents(all, isRunning), lead, testNow)

	want := []string{"sub-first", "sub-a", "sub-b", "sub-recent"}
	if got := nodeIDs(graph.Nodes); !reflect.DeepEqual(got, want) {
		t.Fatalf("node ids = %v, want %v", got, want)
	}
}

func TestBuildGraphNodesCappedAtMaxGraphNodes(t *testing.T) {
	lead := demoLead("lead-alice", agentsdomain.StatusRunning, testNow)
	all := []agentsapp.Summary{lead}
	for index := range maxGraphNodes + 3 {
		id := "sub-" + strconv.Itoa(index)
		all = append(all, demoSub(id, lead.ID, agentsdomain.StatusRunning, testNow.Add(time.Duration(index)*time.Second), testNow))
	}

	graph := buildGraph(all, filterAgents(all, isRunning), lead, testNow)

	if len(graph.Nodes) != maxGraphNodes {
		t.Fatalf("node count = %d, want %d", len(graph.Nodes), maxGraphNodes)
	}
	if graph.Nodes[0].ID != "sub-0" || graph.Nodes[0].Family != agentsdomain.FamilySonnet || graph.Nodes[0].Type != "dev-agent" {
		t.Errorf("first node = %+v", graph.Nodes[0])
	}
}

func TestBuildGraphSetsLeadFamilyAndID(t *testing.T) {
	lead := demoLead("lead-alice", agentsdomain.StatusRunning, testNow)

	graph := buildGraph([]agentsapp.Summary{lead}, []agentsapp.Summary{lead}, lead, testNow)

	if graph.LeadID != "lead-alice" || graph.LeadFamily != agentsdomain.FamilyOpus {
		t.Fatalf("graph = %+v", graph)
	}
}

func TestBuildGraphCapKeepsRunningAndMostRecentSubagents(t *testing.T) {
	lead := demoLead("lead-alice", agentsdomain.StatusRunning, testNow)
	all := []agentsapp.Summary{lead}
	for index := range maxGraphNodes {
		id := "old-" + strconv.Itoa(index)
		first := testNow.Add(-time.Duration(60-index) * time.Second)
		all = append(all, demoSub(id, lead.ID, agentsdomain.StatusFinished, first, testNow.Add(-time.Minute)))
	}
	all = append(all,
		demoSub("late-running", lead.ID, agentsdomain.StatusRunning, testNow, testNow),
		demoSub("late-finished", lead.ID, agentsdomain.StatusFinished, testNow, testNow.Add(-time.Second)),
	)

	graph := buildGraph(all, filterAgents(all, isRunning), lead, testNow)

	ids := nodeIDs(graph.Nodes)
	if len(ids) != maxGraphNodes || ids[0] != "late-running" || ids[1] != "late-finished" {
		t.Fatalf("node ids = %v, want running then most recent first", ids)
	}
}

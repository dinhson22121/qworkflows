package application

import (
	"reflect"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
)

func openLead(id string, status agentsdomain.Status, last time.Time) agentsapp.Summary {
	lead := demoLead(id, status, last)
	lead.Open = true
	return lead
}

func TestBuildGraphListsRunningLeadsBeforeOpenLeads(t *testing.T) {
	idle := openLead("lead-open", agentsdomain.StatusFinished, testNow)
	running := demoLead("lead-running", agentsdomain.StatusRunning, testNow.Add(-time.Minute))
	closed := demoLead("lead-closed", agentsdomain.StatusFinished, testNow)

	graph := buildGraphFrom([]agentsapp.Summary{idle, running, closed})

	if want := []string{"lead-running", "lead-open"}; !reflect.DeepEqual(leadIDs(graph), want) {
		t.Fatalf("leads = %v, want %v", leadIDs(graph), want)
	}
	if !graph.Leads[0].Running || graph.Leads[1].Running {
		t.Errorf("running flags = %v, %v; want true, false", graph.Leads[0].Running, graph.Leads[1].Running)
	}
}

func TestBuildGraphOpenLeadKeepsItsRunningSubagents(t *testing.T) {
	idle := openLead("lead-open", agentsdomain.StatusFinished, testNow.Add(-time.Hour))
	all := []agentsapp.Summary{
		idle,
		demoSub("sub-live", idle.ID, agentsdomain.StatusRunning, testNow, testNow),
		demoSub("sub-old", idle.ID, agentsdomain.StatusFinished, testNow.Add(-time.Hour), testNow.Add(-time.Hour)),
	}

	graph := buildGraphFrom(all)

	if got := subIDs(graph.Leads[0]); !reflect.DeepEqual(got, []string{"sub-live"}) {
		t.Fatalf("subagents = %v, want [sub-live]", got)
	}
	if !graph.Leads[0].Delegating || graph.Leads[0].Running {
		t.Errorf("delegating = %v running = %v; want true, false", graph.Leads[0].Delegating, graph.Leads[0].Running)
	}
}

func TestWorkspaceOpenLeadDoesNotCountAsRunning(t *testing.T) {
	running := withUsage(demoLead("lead-running", agentsdomain.StatusRunning, testNow), agentsdomain.FamilyOpus, 10)
	idle := withUsage(openLead("lead-open", agentsdomain.StatusFinished, testNow.Add(-time.Hour)), agentsdomain.FamilyOpus, 10)

	workspace := buildWorkspaceWith([]agentsapp.Summary{running, idle}, nil).Execute("", testNow)

	if workspace.KPIs.RunningAgents != 1 || workspace.KPIs.Leads != 1 {
		t.Errorf("kpis = %+v, want one running agent and one lead", workspace.KPIs)
	}
	if len(workspace.Agents) != 1 || workspace.Agents[0].ID != running.ID {
		t.Errorf("agent rows = %+v, want only the running lead", workspace.Agents)
	}
	if len(workspace.Console) != 1 {
		t.Errorf("console = %+v, want only the running lead", workspace.Console)
	}
	if got := leadIDs(workspace.Graph); !reflect.DeepEqual(got, []string{running.ID, idle.ID}) {
		t.Errorf("graph leads = %v", got)
	}
}

func TestWorkspaceSelectsOpenLeadById(t *testing.T) {
	running := demoLead("lead-running", agentsdomain.StatusRunning, testNow)
	idle := openLead("lead-open", agentsdomain.StatusFinished, testNow.Add(-time.Hour))

	workspace := buildWorkspaceWith([]agentsapp.Summary{running, idle}, nil).Execute(idle.ID, testNow)
	focus := workspace.Focus(idle.ID, testNow)

	if workspace.SelectedID != idle.ID {
		t.Fatalf("selected = %q, want %q", workspace.SelectedID, idle.ID)
	}
	if !focus.Found || focus.Running {
		t.Errorf("focus found = %v running = %v; an open lead must not claim it runs", focus.Found, focus.Running)
	}
}

func TestWorkspaceDefaultSelectionNeverPicksOpenLead(t *testing.T) {
	idle := openLead("lead-open", agentsdomain.StatusFinished, testNow.Add(-time.Hour))

	workspace := buildWorkspaceWith([]agentsapp.Summary{idle}, nil).Execute("", testNow)

	if workspace.SelectedID != "" {
		t.Fatalf("selected = %q, want no default", workspace.SelectedID)
	}
	if got := leadIDs(workspace.Graph); !reflect.DeepEqual(got, []string{idle.ID}) {
		t.Fatalf("graph leads = %v, want the open lead shown", got)
	}
}

func TestWorkspaceOpenLeadOlderThanSevenDaysIsNotShown(t *testing.T) {
	stale := openLead("lead-stale", agentsdomain.StatusFinished, testNow.Add(-10*24*time.Hour))

	workspace := buildWorkspaceWith([]agentsapp.Summary{stale}, nil).Execute(stale.ID, testNow)

	if len(workspace.Graph.Leads) != 0 || workspace.SelectedID != "" {
		t.Fatalf("graph = %+v, selected = %q", workspace.Graph, workspace.SelectedID)
	}
}

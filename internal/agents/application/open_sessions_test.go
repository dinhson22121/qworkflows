package application

import (
	"slices"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

type staticOpen map[string]bool

func (s staticOpen) Open() map[string]bool { return s }

type mutableOpen struct{ open map[string]bool }

func (m *mutableOpen) Open() map[string]bool { return m.open }

func TestListAgentsMarksOnlyUnsandboxedOpenLeads(t *testing.T) {
	lead := activeAgent("lead-open", domain.KindLead, testNow.Add(-time.Hour))
	sandboxed := activeAgent("lead-sandbox", domain.KindLead, testNow.Add(-time.Hour))
	sandboxed.Sandbox = "box"
	sub := activeAgent("sub-open", domain.KindSubagent, testNow.Add(-time.Hour))
	closed := activeAgent("lead-closed", domain.KindLead, testNow.Add(-time.Hour))
	sessions := staticOpen{"lead-open": true, "lead-sandbox": true, "sub-open": true}
	uc := ListAgents{Repo: seedRepo(lead, sandboxed, sub, closed), Sessions: sessions}

	got := map[string]Summary{}
	for _, summary := range uc.Execute(testNow) {
		got[summary.ID] = summary
	}

	if !got["lead-open"].Open {
		t.Error("open lead without sandbox is not marked open")
	}
	for _, id := range []string{"lead-sandbox", "sub-open", "lead-closed"} {
		if got[id].Open {
			t.Errorf("%s is marked open", id)
		}
	}
}

func TestListAgentsKeepsStatusAndOrderingWhenLeadIsOpen(t *testing.T) {
	idle := activeAgent("lead-idle", domain.KindLead, testNow.Add(-time.Hour))
	running := activeAgent("lead-running", domain.KindLead, testNow)
	uc := ListAgents{Repo: seedRepo(idle, running), Sessions: staticOpen{"lead-idle": true}}

	summaries := uc.Execute(testNow)

	if ids := summaryIDs(summaries); !slices.Equal(ids, []string{"lead-running", "lead-idle"}) {
		t.Fatalf("order = %v", ids)
	}
	if summaries[1].Status != string(domain.StatusFinished) {
		t.Errorf("open idle lead status = %q, want finished", summaries[1].Status)
	}
}

func TestListAgentsWithoutSessionsMarksNothingOpen(t *testing.T) {
	uc := ListAgents{Repo: seedRepo(activeAgent("lead-a", domain.KindLead, testNow))}

	for _, summary := range uc.Execute(testNow) {
		if summary.Open {
			t.Fatalf("%s open without a session source", summary.ID)
		}
	}
}

func TestPublishStatusChangesReportsOpenAndClosedLeads(t *testing.T) {
	lead := activeAgent("lead-1", domain.KindLead, testNow)
	sessions := &mutableOpen{open: map[string]bool{}}
	published := &recordedEvents{}
	uc := NewPublishStatusChanges(statusRepo{agents: []*domain.Agent{lead}}, published, sessions)

	uc.Execute(testNow)
	if len(published.events) != 0 {
		t.Fatalf("first sight published %d events, want 0", len(published.events))
	}

	sessions.open = map[string]bool{"lead-1": true}
	uc.Execute(testNow.Add(time.Second))
	if len(published.events) != 1 || !published.events[0].Summary.Open {
		t.Fatalf("after opening: events = %+v", published.events)
	}

	sessions.open = map[string]bool{}
	uc.Execute(testNow.Add(2 * time.Second))
	if len(published.events) != 2 || published.events[1].Summary.Open {
		t.Fatalf("after closing: events = %+v", published.events)
	}

	uc.Execute(testNow.Add(3 * time.Second))
	if len(published.events) != 2 {
		t.Fatalf("no change published an event: %d events", len(published.events))
	}
}

func TestPublishStatusChangesIgnoresOpenStateOfSandboxedLeadsAndSubagents(t *testing.T) {
	sandboxed := activeAgent("lead-sandbox", domain.KindLead, testNow)
	sandboxed.Sandbox = "box"
	sub := activeAgent("sub-1", domain.KindSubagent, testNow)
	sessions := &mutableOpen{open: map[string]bool{}}
	published := &recordedEvents{}
	uc := NewPublishStatusChanges(statusRepo{agents: []*domain.Agent{sandboxed, sub}}, published, sessions)
	uc.Execute(testNow)

	sessions.open = map[string]bool{"lead-sandbox": true, "sub-1": true}
	uc.Execute(testNow.Add(time.Second))

	if len(published.events) != 0 {
		t.Fatalf("events = %+v, want none", published.events)
	}
}

func TestPublishStatusChangesWithoutSessionsKeepsOldBehaviour(t *testing.T) {
	lead := activeAgent("lead-1", domain.KindLead, testNow)
	published := &recordedEvents{}
	uc := NewPublishStatusChanges(statusRepo{agents: []*domain.Agent{lead}}, published, nil)

	uc.Execute(testNow)
	uc.Execute(testNow.Add(domain.RunningWindowLead + time.Second))

	if len(published.events) != 1 || published.events[0].Summary.Open {
		t.Fatalf("events = %+v, want one status event without Open", published.events)
	}
}

package application

import (
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

type statusRepo struct {
	AgentRepository
	agents []*domain.Agent
}

func (r statusRepo) Each(visit func(*domain.Agent)) {
	for _, agent := range r.agents {
		visit(agent)
	}
}

type recordedEvents struct{ events []Event }

func (r *recordedEvents) Publish(event Event) { r.events = append(r.events, event) }

func TestPublishStatusChangesReportsAnAgentThatOnlyWentQuiet(t *testing.T) {
	start := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	lead := domain.NewLead("lead-1", "p")
	lead.FirstSeen, lead.LastActivity = start, start
	published := &recordedEvents{}
	uc := NewPublishStatusChanges(statusRepo{agents: []*domain.Agent{lead}}, published, nil)

	uc.Execute(start.Add(time.Second))
	uc.Execute(start.Add(2 * time.Second))
	if len(published.events) != 0 {
		t.Fatalf("events while nothing changed = %d, want 0", len(published.events))
	}

	uc.Execute(start.Add(domain.RunningWindowLead))
	uc.Execute(start.Add(domain.RunningWindowLead + time.Second))
	if len(published.events) != 1 {
		t.Fatalf("events after going quiet = %d, want 1", len(published.events))
	}
	if got := published.events[0]; got.Kind != EventAgentChanged || got.AgentID != "lead-1" || got.Summary.Status != StatusFinished {
		t.Errorf("event = %+v", got)
	}
}

func TestPublishStatusChangesReportsAFinishedSubagentLeavingTheGraphOnce(t *testing.T) {
	start := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	subagent := domain.NewSubagent("sub-1", "lead-1", "p")
	subagent.FirstSeen, subagent.LastActivity, subagent.Finished = start, start, true
	published := &recordedEvents{}
	uc := NewPublishStatusChanges(statusRepo{agents: []*domain.Agent{subagent}}, published, nil)

	uc.Execute(start.Add(time.Second))
	uc.Execute(start.Add(FinishedSubagentLinger))
	if len(published.events) != 0 {
		t.Fatalf("events while it lingers = %d, want 0", len(published.events))
	}

	uc.Execute(start.Add(FinishedSubagentLinger + time.Second))
	uc.Execute(start.Add(FinishedSubagentLinger + 2*time.Second))
	if len(published.events) != 1 || published.events[0].AgentID != "sub-1" {
		t.Fatalf("events after it left = %+v, want one for sub-1", published.events)
	}
}

func TestPublishStatusChangesReportsNoLeavingForASubagentThatWorksAgain(t *testing.T) {
	start := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	subagent := domain.NewSubagent("sub-1", "lead-1", "p")
	subagent.FirstSeen, subagent.LastActivity, subagent.Finished = start, start, true
	published := &recordedEvents{}
	uc := NewPublishStatusChanges(statusRepo{agents: []*domain.Agent{subagent}}, published, nil)
	uc.Execute(start.Add(time.Second))

	resumed := start.Add(10 * time.Second)
	subagent.Finished, subagent.LastActivity = false, resumed
	uc.Execute(resumed)
	uc.Execute(start.Add(FinishedSubagentLinger + time.Second))

	if len(published.events) != 1 || published.events[0].Summary.Status != StatusRunning {
		t.Fatalf("events = %+v, want only the change to running", published.events)
	}
}

func TestPublishStatusChangesStaysQuietAboutOldFinishedSubagents(t *testing.T) {
	start := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	subagent := domain.NewSubagent("sub-1", "lead-1", "p")
	subagent.FirstSeen, subagent.LastActivity, subagent.Finished = start, start, true
	published := &recordedEvents{}
	uc := NewPublishStatusChanges(statusRepo{agents: []*domain.Agent{subagent}}, published, nil)

	uc.Execute(start.Add(time.Hour))
	uc.Execute(start.Add(time.Hour + time.Second))

	if len(published.events) != 0 {
		t.Fatalf("events = %+v, want none", published.events)
	}
}

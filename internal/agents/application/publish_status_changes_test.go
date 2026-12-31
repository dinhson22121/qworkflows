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

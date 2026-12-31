package application

import (
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

type PublishStatusChanges struct {
	repo      AgentRepository
	publisher EventPublisher
	sessions  OpenSessions
	last      map[string]domain.Status
	lastOpen  map[string]bool
}

func NewPublishStatusChanges(repo AgentRepository, publisher EventPublisher, sessions OpenSessions) *PublishStatusChanges {
	return &PublishStatusChanges{
		repo:      repo,
		publisher: publisher,
		sessions:  sessions,
		last:      map[string]domain.Status{},
		lastOpen:  map[string]bool{},
	}
}

func (uc *PublishStatusChanges) Execute(now time.Time) {
	open := openSessionsOf(uc.sessions)
	var changed []Summary
	uc.repo.Each(func(agent *domain.Agent) {
		status := agent.Status(now)
		isOpen := isOpenLead(agent, open)
		previous, known := uc.last[agent.ID]
		previousOpen := uc.lastOpen[agent.ID]
		uc.last[agent.ID] = status
		uc.lastOpen[agent.ID] = isOpen
		if known && (previous != status || previousOpen != isOpen) {
			changed = append(changed, SummarizeOpen(agent, now, open))
		}
	})
	for _, summary := range changed {
		uc.publisher.Publish(Event{Kind: EventAgentChanged, AgentID: summary.ID, Summary: &summary})
	}
}

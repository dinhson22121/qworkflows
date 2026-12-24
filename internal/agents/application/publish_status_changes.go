package application

import (
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

type PublishStatusChanges struct {
	repo      AgentRepository
	publisher EventPublisher
	last      map[string]domain.Status
}

func NewPublishStatusChanges(repo AgentRepository, publisher EventPublisher) *PublishStatusChanges {
	return &PublishStatusChanges{repo: repo, publisher: publisher, last: map[string]domain.Status{}}
}

func (uc *PublishStatusChanges) Execute(now time.Time) {
	var changed []Summary
	uc.repo.Each(func(agent *domain.Agent) {
		status := agent.Status(now)
		previous, known := uc.last[agent.ID]
		uc.last[agent.ID] = status
		if known && previous != status {
			changed = append(changed, Summarize(agent, now))
		}
	})
	for _, summary := range changed {
		uc.publisher.Publish(Event{Kind: EventAgentChanged, AgentID: summary.ID, Summary: &summary})
	}
}

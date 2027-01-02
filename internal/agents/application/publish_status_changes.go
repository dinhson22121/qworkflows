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
	lingering map[string]bool
}

func NewPublishStatusChanges(repo AgentRepository, publisher EventPublisher, sessions OpenSessions) *PublishStatusChanges {
	return &PublishStatusChanges{
		repo:      repo,
		publisher: publisher,
		sessions:  sessions,
		last:      map[string]domain.Status{},
		lastOpen:  map[string]bool{},
		lingering: map[string]bool{},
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
		left := uc.leftTheGraph(agent, status, now)
		if known && (previous != status || previousOpen != isOpen || left) {
			changed = append(changed, SummarizeOpen(agent, now, open))
		}
	})
	for _, summary := range changed {
		uc.publisher.Publish(Event{Kind: EventAgentChanged, AgentID: summary.ID, Summary: &summary})
	}
}

func (uc *PublishStatusChanges) leftTheGraph(agent *domain.Agent, status domain.Status, now time.Time) bool {
	lingers := agent.Kind == domain.KindSubagent &&
		status == domain.StatusFinished &&
		now.Sub(agent.LastActivity) <= FinishedSubagentLinger
	if lingers {
		uc.lingering[agent.ID] = true
		return false
	}
	left := uc.lingering[agent.ID] && status == domain.StatusFinished
	delete(uc.lingering, agent.ID)
	return left
}

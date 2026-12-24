package application

import (
	"fmt"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

type IngestMeta struct {
	Repo      AgentRepository
	Publisher EventPublisher
	Now       func() time.Time
}

func (uc IngestMeta) Execute(source domain.Source, data []byte) error {
	if source.Kind != domain.SourceSubagentMeta {
		return nil
	}
	meta, err := domain.ParseMeta(data)
	if err != nil {
		return fmt.Errorf("ingest meta for agent %s: %w", source.AgentID, err)
	}
	var summary Summary
	uc.Repo.Mutate(source.AgentID,
		func() *domain.Agent {
			return domain.NewAgent(source)
		},
		func(agent *domain.Agent) {
			agent.AttachTo(source.SessionID)
			agent.ApplyMeta(meta)
			summary = snapshotOf(agent, uc.Now)
		},
	)
	uc.Publisher.Publish(Event{Kind: EventAgentChanged, AgentID: source.AgentID, Summary: &summary})
	return nil
}

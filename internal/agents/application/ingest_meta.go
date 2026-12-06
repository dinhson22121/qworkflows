package application

import (
	"fmt"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

type IngestMeta struct {
	Repo      AgentRepository
	Publisher EventPublisher
	Resolver  domain.TeamResolver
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
			return domain.NewSubagent(source.AgentID, source.SessionID, source.ProjectDir)
		},
		func(agent *domain.Agent) {
			agent.ApplyMeta(meta)
			summary = snapshotOf(agent, uc.Resolver, uc.Now)
		},
	)
	uc.Publisher.Publish(Event{Kind: EventAgentChanged, AgentID: source.AgentID, Summary: &summary})
	return nil
}

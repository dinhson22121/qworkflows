package application

import (
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

const SnapshotStateVersion = 1

type FileSnapshot struct {
	Path     string               `json:"path"`
	Offset   int64                `json:"offset"`
	Size     int64                `json:"size"`
	HeadHash string               `json:"head_hash"`
	TailHash string               `json:"tail_hash"`
	Agent    domain.AgentSnapshot `json:"agent"`
}

type Snapshot struct {
	StateVersion  int                     `json:"state_version"`
	FilterVersion int                     `json:"filter_version"`
	Files         map[string]FileSnapshot `json:"files"`
}

type SnapshotStore interface {
	Load() (Snapshot, bool)
	Save(snap Snapshot) error
}

type RestoreSnapshot struct {
	Repo      AgentRepository
	Publisher EventPublisher
	Now       func() time.Time
}

func (uc RestoreSnapshot) Execute(snap domain.AgentSnapshot) {
	var summary Summary
	uc.Repo.Mutate(snap.ID,
		func() *domain.Agent {
			return domain.RestoreAgent(snap)
		},
		func(agent *domain.Agent) {
			agent.ApplySnapshot(snap)
			summary = snapshotOf(agent, uc.Now)
		},
	)
	if uc.Publisher != nil {
		uc.Publisher.Publish(Event{Kind: EventAgentChanged, AgentID: snap.ID, Summary: &summary})
	}
}

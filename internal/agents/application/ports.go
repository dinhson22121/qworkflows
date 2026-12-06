package application

import "github.com/dinhson22121/qworkflows/internal/agents/domain"

type EventKind string

const (
	EventAgentChanged EventKind = "agent_changed"
	EventMessage      EventKind = "message"
	EventTokens       EventKind = "tokens"
)

type Event struct {
	Kind    EventKind
	AgentID string
	Message *domain.Message
	Summary *Summary
}

type EventPublisher interface {
	Publish(event Event)
}

type AgentRepository interface {
	Mutate(id string, create func() *domain.Agent, fn func(*domain.Agent))
	Get(id string) (*domain.Agent, bool)
	List() []*domain.Agent
}

type SequencedEvent struct {
	ID int64
	Event
}

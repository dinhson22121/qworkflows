package application

import "github.com/dinhson22121/qworkflows/internal/agents/domain"

type EventKind string

const (
	EventAgentChanged    EventKind = "agent_changed"
	EventMessage         EventKind = "message"
	EventTokens          EventKind = "tokens"
	EventLeadsChanged    EventKind = "leads_changed"
	EventReadingProgress EventKind = "reading_progress"
)

type ReadingStatus struct {
	Active  bool
	Percent int
}

type Event struct {
	Kind    EventKind
	AgentID string
	Message *domain.Message
	Summary *Summary
	Reading *ReadingStatus
}

type EventPublisher interface {
	Publish(event Event)
}

type AgentRepository interface {
	Mutate(id string, create func() *domain.Agent, fn func(*domain.Agent))
	Get(id string) (*domain.Agent, bool)
	List() []*domain.Agent
	Each(visit func(*domain.Agent))
}

// OpenSessions reports the session ids that are open on this host.
type OpenSessions interface {
	Open() map[string]bool
}

type TranscriptLoader interface {
	LoadMessages(sandbox, path string) ([]domain.Message, error)
}

// WorkspaceLocator tells where a session was started when its transcript does not say so.
type WorkspaceLocator interface {
	Workspace(sessionID string) string
}

const NoReplay int64 = -1

type SequencedEvent struct {
	ID int64
	Event
}

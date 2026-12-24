package application

import "time"

const (
	SourceClaudeCode = "claude_code"
	SourceAgy        = "agy"
)

type RecordedAgent struct {
	ID           string
	ParentID     string
	Project      string
	Branch       string
	Ticket       string
	Source       string
	AgentType    string
	Description  string
	Model        string
	ModelFamily  string
	Status       string
	Tokens       int64
	FirstSeen    time.Time
	LastActivity time.Time
	Duration     time.Duration
}

// RecordedAgents is the port through which leadchat reads the agents recorded by the agents context.
type RecordedAgents interface {
	Recent(now time.Time) []RecordedAgent
	Find(id string, now time.Time) (RecordedAgent, bool)
}

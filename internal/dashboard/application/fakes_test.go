package application

import (
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

type fakeAgents struct {
	agents []agentsapp.Summary
}

func (f fakeAgents) Execute(time.Time) []agentsapp.Summary {
	return f.agents
}

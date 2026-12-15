package application

import (
	"context"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

type fakeAgents struct {
	agents []agentsapp.Summary
}

func (f fakeAgents) Execute(time.Time) []agentsapp.Summary {
	return f.agents
}

type fakeInspector struct {
	statuses map[string]BranchStatus
	calls    []string
}

func (f *fakeInspector) Inspect(_ context.Context, cwd, branch string) BranchStatus {
	f.calls = append(f.calls, cwd+"|"+branch)
	return f.statuses[branch]
}

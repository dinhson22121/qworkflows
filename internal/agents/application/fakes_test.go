package application

import (
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

const (
	testSessionID  = "session-1"
	testAgentID    = "agent-abc"
	testProjectDir = "-work-demo-app"
	testCwd        = "/work/demo/app"
)

var testNow = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

type fakeRepo struct {
	agents map[string]*domain.Agent
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{agents: map[string]*domain.Agent{}}
}

func (r *fakeRepo) Mutate(id string, create func() *domain.Agent, fn func(*domain.Agent)) {
	agent, ok := r.agents[id]
	if !ok {
		agent = create()
		r.agents[id] = agent
	}
	fn(agent)
}

func (r *fakeRepo) Get(id string) (*domain.Agent, bool) {
	agent, ok := r.agents[id]
	if !ok {
		return nil, false
	}
	return agent.Clone(), true
}

func (r *fakeRepo) List() []*domain.Agent {
	agents := make([]*domain.Agent, 0, len(r.agents))
	for _, agent := range r.agents {
		agents = append(agents, agent.Clone())
	}
	return agents
}

func (r *fakeRepo) Each(visit func(*domain.Agent)) {
	for _, agent := range r.agents {
		visit(agent)
	}
}

type fakePublisher struct {
	events []Event
}

func (p *fakePublisher) Publish(event Event) {
	p.events = append(p.events, event)
}

func (p *fakePublisher) kinds() []EventKind {
	kinds := make([]EventKind, 0, len(p.events))
	for _, event := range p.events {
		kinds = append(kinds, event.Kind)
	}
	return kinds
}

func leadSource() domain.Source {
	return domain.Source{Kind: domain.SourceMain, ProjectDir: testProjectDir, SessionID: testSessionID}
}

func subagentSource() domain.Source {
	return domain.Source{
		Kind:       domain.SourceSubagent,
		ProjectDir: testProjectDir,
		SessionID:  testSessionID,
		AgentID:    testAgentID,
	}
}

func userLine(text string) []byte {
	return []byte(`{"type":"user","timestamp":"2026-01-01T10:00:00Z","cwd":"` + testCwd +
		`","gitBranch":"main","message":{"content":"` + text + `"}}`)
}

func assistantLine(messageID, model string) []byte {
	return []byte(`{"type":"assistant","timestamp":"2026-01-01T10:01:00Z","message":{"id":"` + messageID +
		`","model":"` + model + `","content":[{"type":"text","text":"hi"}],` +
		`"usage":{"input_tokens":10,"output_tokens":5}}}`)
}

func toolResultLine(toolUseID string) []byte {
	return []byte(`{"type":"user","timestamp":"2026-01-01T10:02:00Z","message":{"content":[` +
		`{"type":"tool_result","tool_use_id":"` + toolUseID + `","content":"done"}]}}`)
}

func toolUseLine(toolUseID string) []byte {
	return []byte(`{"type":"assistant","timestamp":"2026-01-01T10:00:30Z","message":{"id":"m-tool",` +
		`"model":"claude-haiku-4","content":[{"type":"tool_use","id":"` + toolUseID +
		`","name":"Bash","input":{"command":"ls"}}]}}`)
}

func invalidLine() []byte {
	return []byte(`not json`)
}

func systemLine() []byte {
	return []byte(`{"type":"system","timestamp":"2026-01-01T10:00:00Z"}`)
}

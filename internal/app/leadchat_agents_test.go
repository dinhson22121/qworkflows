package app

import (
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
	agentsinfra "github.com/dinhson22121/qworkflows/internal/agents/infrastructure"
	leadchatapp "github.com/dinhson22121/qworkflows/internal/leadchat/application"
)

func seededAgents(t *testing.T) recordedAgentsAdapter {
	t.Helper()
	repo := agentsinfra.NewMemoryRepository()
	repo.Mutate("agy-1", func() *agentsdomain.Agent {
		return agentsdomain.NewAgent(agentsdomain.Source{Kind: agentsdomain.SourceMain, Tool: agentsdomain.ToolAgy, ProjectDir: agentsdomain.ToolAgy, SessionID: "agy-1"})
	}, func(a *agentsdomain.Agent) { a.Branch = "feat/QES-149-chat-page" })
	return recordedAgentsAdapter{agents: agentsapp.ListAgents{Repo: repo}}
}

func TestRecordedAgentsAdapterMapsSummaryFields(t *testing.T) {
	adapter := seededAgents(t)

	agent, found := adapter.Find("agy-1", time.Now())

	if !found || agent.Source != leadchatapp.SourceAgy || agent.Ticket != "QES-149" || agent.Branch != "feat/QES-149-chat-page" {
		t.Fatalf("mapped agent = %+v found=%v", agent, found)
	}
	if _, found := adapter.Find("missing", time.Now()); found {
		t.Fatal("unknown agent reported as found")
	}
	if got := adapter.Recent(time.Now()); len(got) != 1 {
		t.Fatalf("recent = %d agents, want 1", len(got))
	}
}

func TestSourceOfDefaultsToClaudeCode(t *testing.T) {
	if sourceOf(agentsdomain.ToolAgy) != leadchatapp.SourceAgy || sourceOf("") != leadchatapp.SourceClaudeCode {
		t.Fatal("source mapping changed")
	}
}

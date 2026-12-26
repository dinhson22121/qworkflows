package application

import (
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
)

func TestFocusKeepsOneAgentAndItsOwnSubagents(t *testing.T) {
	now := time.Now()
	agent := func(id, parent, kind string) agentsapp.Summary {
		return agentsapp.Summary{
			ID:           id,
			ParentID:     parent,
			Kind:         kind,
			Status:       agentsapp.StatusRunning,
			Model:        "claude-sonnet-4-5",
			ModelFamily:  "sonnet",
			Tokens:       agentsdomain.TokenUsage{Input: 1000, Output: 500},
			FirstSeen:    now,
			LastActivity: now,
		}
	}
	ws := Workspace{Recent: []agentsapp.Summary{
		agent("lead", "", agentsapp.KindLead),
		agent("child", "lead", agentsapp.KindSubagent),
		agent("other", "", agentsapp.KindLead),
	}}

	focus := ws.Focus("lead", now)

	if !focus.Found || len(focus.Feed) != 2 || len(focus.Console) != 2 || len(focus.Delegated) != 1 || focus.Delegated[0].ID != "child" {
		t.Fatalf("focus = %+v", focus)
	}
	got := focus.Delegated[0]
	if got.Model != "claude-sonnet-4-5" || got.Family != "sonnet" || got.Tokens != 1500 || !got.Running {
		t.Fatalf("delegated = %+v, want model/family/tokens/running", got)
	}
	if missing := ws.Focus("nobody", now); missing.Found || missing.Feed != nil {
		t.Fatalf("unknown agent focus = %+v", missing)
	}
}

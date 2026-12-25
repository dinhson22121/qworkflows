package application

import (
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

func TestFocusKeepsOneAgentAndItsOwnSubagents(t *testing.T) {
	now := time.Now()
	agent := func(id, parent, kind string) agentsapp.Summary {
		return agentsapp.Summary{ID: id, ParentID: parent, Kind: kind, Status: agentsapp.StatusRunning, FirstSeen: now, LastActivity: now}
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
	if missing := ws.Focus("nobody", now); missing.Found || missing.Feed != nil {
		t.Fatalf("unknown agent focus = %+v", missing)
	}
}

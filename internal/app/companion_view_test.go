package app

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
	agentsinfra "github.com/dinhson22121/qworkflows/internal/agents/infrastructure"
	companionapp "github.com/dinhson22121/qworkflows/internal/companion/application"
	leadchatapp "github.com/dinhson22121/qworkflows/internal/leadchat/application"
	leadchatdomain "github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

type silentPublisher struct{}

func (silentPublisher) Publish(agentsapp.Event) {}

type fixedLeads []leadchatapp.SessionInfo

func (f fixedLeads) Execute(user string) []leadchatapp.SessionInfo {
	if user != "dev" {
		return nil
	}
	return f
}

func transcriptLine(t *testing.T, kind string, content any, stopReason ...string) []byte {
	t.Helper()
	line, err := json.Marshal(map[string]any{
		"type": kind, "uuid": kind + time.Now().String(), "gitBranch": "feat/SHOP-1", "cwd": "/tmp/shop",
		"timestamp": time.Now().UTC().Format(time.RFC3339Nano),
		"message":   map[string]any{"role": kind, "model": "claude-sonnet-5-6", "content": content, "stop_reason": strings.Join(stopReason, "")},
	})
	if err != nil {
		t.Fatal(err)
	}
	return line
}

func viewOf(t *testing.T) observatoryAdapter {
	t.Helper()
	repo := agentsinfra.NewMemoryRepository()
	ingest := agentsapp.IngestTranscript{Repo: repo, Publisher: silentPublisher{}, Now: time.Now}
	use := func(name string, input any) []map[string]any {
		return []map[string]any{{"type": "tool_use", "id": "t1", "name": name, "input": input}}
	}
	failed := []map[string]any{{"type": "tool_result", "tool_use_id": "t1", "is_error": true, "content": "exit 1"}}
	feed := func(session string, lines ...[]byte) {
		ingest.Execute(agentsapp.IngestInput{Source: agentsdomain.Source{Kind: agentsdomain.SourceMain, SessionID: session, ProjectDir: "-tmp-shop"}, Lines: lines})
	}
	feed("asking", transcriptLine(t, "assistant", use("AskUserQuestion", map[string]any{"questions": []any{}})))
	feed("failing", transcriptLine(t, "assistant", use("Bash", map[string]any{"command": "make"})), transcriptLine(t, "user", failed))
	feed("replied", transcriptLine(t, "assistant", []map[string]any{{"type": "text", "text": "done"}}, "end_turn"))
	view := observatoryAdapter{agents: agentsapp.ListAgents{Repo: repo}, now: time.Now, line: shortLine,
		leads: fixedLeads{{ID: "lead-1", Project: "shop", Title: "Rounding", State: leadchatdomain.StateWaitingApproval}}}
	view.workspace.Agents, view.history.Agents = view.agents, view.agents
	return view
}

func TestCompanionSignalsWaitingFinishedAndFailing(t *testing.T) {
	signals := signalAdapter{view: viewOf(t)}.Signals(context.Background(), "dev")

	var keys []string
	for _, s := range signals {
		keys = append(keys, s.Key)
		if s.Subject == "" {
			t.Errorf("%s has no subject", s.Key)
		}
	}
	for _, want := range []string{"waiting:asking", "failing:failing", "finished:replied", "lead:lead-1"} {
		if !slices.Contains(keys, want) {
			t.Errorf("no %s in %v", want, keys)
		}
	}
}

func TestCompanionLooksAtAgentsHistoryAndCost(t *testing.T) {
	view := viewOf(t)
	ctx := companionapp.WithUser(context.Background(), "dev")

	agents, _ := view.Agents(ctx)
	history, _ := view.History(ctx, "")
	cost, _ := view.Cost(ctx)

	for name, got := range map[string]string{"agents": agents, "history": history, "cost": cost} {
		if !strings.Contains(got, "tokens") {
			t.Errorf("%s = %q", name, got)
		}
	}
	if !strings.Contains(agents, "task: feat/SHOP-1") || !strings.Contains(agents, "lead id=lead-1") {
		t.Errorf("agents = %q", agents)
	}
}

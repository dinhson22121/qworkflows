package infrastructure

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

type discardEvents struct{}

func (discardEvents) Publish(application.Event) {}

func writeAgy(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func waitForAgent(t *testing.T, repo *MemoryRepository, id string, ready func(*domain.Agent) bool) *domain.Agent {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if agent, ok := repo.Get(id); ok && ready(agent) {
			return agent
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("agent %s never became ready", id)
	return nil
}

func TestWatcherReadsAgyConversationsCreatedLater(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "brain")
	repo := NewMemoryRepository()
	watcher := &Watcher{
		Root: root, Classify: domain.ClassifyAgySource, WatchDir: domain.IsAgyDirWatched, Tailer: NewTailer(), Debounce: time.Millisecond,
		Meta:        application.IngestMeta{Repo: repo, Publisher: discardEvents{}},
		Transcripts: application.IngestTranscript{Repo: repo, Publisher: discardEvents{}, Workspaces: &AgyWorkspaces{HistoryPath: filepath.Join(base, "history.jsonl")}},
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		watcher.RunWhenPresent(ctx, 5*time.Millisecond)
	}()
	defer func() {
		cancel()
		<-done
	}()

	prompt := `{"step_index":1,"source":"USER_EXPLICIT","type":"USER_INPUT","created_at":"2026-12-24T10:00:00Z","content":"hi"}` + "\n"
	writeAgy(t, filepath.Join(base, "history.jsonl"), `{"conversationId":"c1","workspace":"/w/shop"}`+"\nbroken\n")
	writeAgy(t, filepath.Join(root, "c1", ".system_generated", "logs", "transcript.jsonl"), prompt)
	lead := waitForAgent(t, repo, "c1", func(a *domain.Agent) bool { return len(a.Messages) == 1 })
	if lead.Kind != domain.KindLead || lead.Project != "shop" || lead.Tool != domain.ToolAgy {
		t.Errorf("lead = %+v", lead)
	}

	writeAgy(t, filepath.Join(root, "s1", ".system_generated", "logs", "transcript.jsonl"), prompt)
	waitForAgent(t, repo, "s1", func(a *domain.Agent) bool { return len(a.Messages) == 1 })
	writeAgy(t, filepath.Join(root, "c1", ".system_generated", "subagents", "s1.json"), `{"subagentDescriptor":{"typeName":"research","role":"Auditor"}}`)
	child := waitForAgent(t, repo, "s1", func(a *domain.Agent) bool { return a.ParentID != "" })
	if child.Kind != domain.KindSubagent || child.ParentID != "c1" || child.AgentType != "research" || len(child.Messages) != 1 {
		t.Errorf("child = %+v", child)
	}
}

func TestAgyWorkspacesFollowsTheHistoryFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	workspaces := &AgyWorkspaces{HistoryPath: path}
	if got := workspaces.Workspace("c1"); got != "" {
		t.Errorf("workspace without a history file = %q", got)
	}
	writeAgy(t, path, `{"conversationId":"c1","workspace":"/w/a"}`+"\n"+`{"conversationId":"c2","workspace":"relative"}`+"\n")
	if workspaces.Workspace("c1") != "/w/a" || workspaces.Workspace("c2") != "" {
		t.Errorf("workspaces = %q, %q", workspaces.Workspace("c1"), workspaces.Workspace("c2"))
	}
	writeAgy(t, path, `{"conversationId":"c1","workspace":"/w/longer"}`+"\n")
	if got := workspaces.Workspace("c1"); got != "/w/longer" {
		t.Errorf("workspace after a change = %q", got)
	}
}

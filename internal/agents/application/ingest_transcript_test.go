package application

import (
	"slices"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

func TestIngestTranscriptEventKinds(t *testing.T) {
	tests := []struct {
		name     string
		source   domain.Source
		seed     [][]byte
		reset    bool
		lines    [][]byte
		wantKind []EventKind
	}{
		{
			name:     "new lead with user text publishes changed and message",
			source:   leadSource(),
			lines:    [][]byte{userLine("hello")},
			wantKind: []EventKind{EventAgentChanged, EventMessage},
		},
		{
			name:     "assistant usage adds tokens event",
			source:   leadSource(),
			lines:    [][]byte{assistantLine("m1", "claude-opus-4")},
			wantKind: []EventKind{EventAgentChanged, EventMessage, EventTokens},
		},
		{
			name:     "new agent with nothing parsed still publishes changed",
			source:   subagentSource(),
			lines:    [][]byte{invalidLine(), systemLine()},
			wantKind: []EventKind{EventAgentChanged},
		},
		{
			name:     "existing agent with nothing parsed publishes nothing",
			source:   leadSource(),
			seed:     [][]byte{userLine("seed")},
			lines:    [][]byte{invalidLine()},
			wantKind: nil,
		},
		{
			name:     "existing agent with same usage again publishes no tokens event",
			source:   leadSource(),
			seed:     [][]byte{assistantLine("m1", "claude-opus-4")},
			lines:    [][]byte{toolResultLine("missing")},
			wantKind: []EventKind{EventAgentChanged},
		},
		{
			name:     "tool result attaching to existing tool use publishes message",
			source:   leadSource(),
			seed:     [][]byte{toolUseLine("t1")},
			lines:    [][]byte{toolResultLine("t1")},
			wantKind: []EventKind{EventAgentChanged, EventMessage},
		},
		{
			name:     "reset on existing agent clears tokens and publishes tokens event",
			source:   leadSource(),
			seed:     [][]byte{assistantLine("m1", "claude-opus-4")},
			reset:    true,
			lines:    [][]byte{userLine("fresh")},
			wantKind: []EventKind{EventAgentChanged, EventMessage, EventTokens},
		},
		{
			name:     "non transcript source is ignored",
			source:   domain.Source{Kind: domain.SourceSubagentMeta, AgentID: testAgentID, SessionID: testSessionID},
			lines:    [][]byte{userLine("hello")},
			wantKind: nil,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := newFakeRepo()
			publisher := &fakePublisher{}
			uc := IngestTranscript{Repo: repo, Publisher: publisher}
			if tc.seed != nil {
				uc.Execute(IngestInput{Source: tc.source, Lines: tc.seed})
			}
			publisher.events = nil

			uc.Execute(IngestInput{Source: tc.source, Lines: tc.lines, Reset: tc.reset})

			if got := publisher.kinds(); !slices.Equal(got, tc.wantKind) {
				t.Fatalf("event kinds = %v, want %v", got, tc.wantKind)
			}
		})
	}
}

func TestIngestTranscriptAgentIdentity(t *testing.T) {
	tests := []struct {
		name     string
		source   domain.Source
		wantID   string
		wantKind domain.Kind
	}{
		{name: "main source keyed by session", source: leadSource(), wantID: testSessionID, wantKind: domain.KindLead},
		{name: "subagent source keyed by agent id", source: subagentSource(), wantID: testAgentID, wantKind: domain.KindSubagent},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := newFakeRepo()
			uc := IngestTranscript{Repo: repo, Publisher: &fakePublisher{}}

			uc.Execute(IngestInput{Source: tc.source, Lines: [][]byte{userLine("hello")}})

			agent, found := repo.Get(tc.wantID)
			if !found {
				t.Fatalf("agent %q not stored", tc.wantID)
			}
			if agent.Kind != tc.wantKind {
				t.Fatalf("kind = %q, want %q", agent.Kind, tc.wantKind)
			}
			if agent.ProjectDir != testProjectDir {
				t.Fatalf("project dir = %q, want %q", agent.ProjectDir, testProjectDir)
			}
		})
	}
}

func TestIngestTranscriptResetClearsTokens(t *testing.T) {
	repo := newFakeRepo()
	uc := IngestTranscript{Repo: repo, Publisher: &fakePublisher{}}
	uc.Execute(IngestInput{Source: leadSource(), Lines: [][]byte{assistantLine("m1", "claude-opus-4")}})

	uc.Execute(IngestInput{Source: leadSource(), Lines: [][]byte{userLine("fresh")}, Reset: true})

	agent, _ := repo.Get(testSessionID)
	if total := agent.TotalTokens().Total(); total != 0 {
		t.Fatalf("total tokens after reset = %d, want 0", total)
	}
	if len(agent.Messages) != 1 {
		t.Fatalf("messages after reset = %d, want 1", len(agent.Messages))
	}
}

func TestIngestTranscriptResetKeepsSubagentMetaAndBumpsEpoch(t *testing.T) {
	repo := newFakeRepo()
	uc := IngestTranscript{Repo: repo, Publisher: &fakePublisher{}}
	IngestMeta{Repo: repo, Publisher: &fakePublisher{}}.Execute(metaSource(), []byte(`{"agentType":"explore","finished":true}`))
	uc.Execute(IngestInput{Source: subagentSource(), Lines: [][]byte{userLine("old one"), userLine("old two")}})
	oldSeq := maxSeq(t, repo, testAgentID)

	uc.Execute(IngestInput{Source: subagentSource(), Lines: [][]byte{userLine("fresh")}, Reset: true})

	agent, _ := repo.Get(testAgentID)
	if agent.AgentType != "explore" || !agent.Finished {
		t.Fatalf("meta lost after reset: type=%q finished=%v", agent.AgentType, agent.Finished)
	}
	if agent.Epoch != 1 {
		t.Fatalf("Epoch = %d, want 1", agent.Epoch)
	}
	if len(agent.Messages) != 1 || agent.Messages[0].Seq <= oldSeq {
		t.Fatalf("messages after reset = %+v, want one message with seq above %d", agent.Messages, oldSeq)
	}
}

func maxSeq(t *testing.T, repo *fakeRepo, id string) int64 {
	t.Helper()
	agent, found := repo.Get(id)
	if !found {
		t.Fatalf("agent %q not stored", id)
	}
	var highest int64
	for _, msg := range agent.Messages {
		highest = max(highest, msg.Seq)
	}
	return highest
}

func TestIngestTranscriptPublishesEventPayloads(t *testing.T) {
	repo := newFakeRepo()
	publisher := &fakePublisher{}
	uc := IngestTranscript{Repo: repo, Publisher: publisher}

	uc.Execute(IngestInput{Source: subagentSource(), Lines: [][]byte{userLine("payload")}})

	if len(publisher.events) != 2 {
		t.Fatalf("events = %d, want 2", len(publisher.events))
	}
	if got := publisher.events[0]; got.AgentID != testAgentID || got.Message != nil {
		t.Fatalf("agent_changed event = %+v, want agent id %q and no message", got, testAgentID)
	}
	msgEvent := publisher.events[1]
	if msgEvent.AgentID != testAgentID || msgEvent.Message == nil || msgEvent.Message.Text != "payload" {
		t.Fatalf("message event = %+v, want payload message for %q", msgEvent, testAgentID)
	}
}

func TestIngestTranscriptCompactsMessagesForOldFinishedAgent(t *testing.T) {
	repo := newFakeRepo()
	publisher := &fakePublisher{}
	now := time.Date(2026, 4, 20, 12, 0, 0, 0, time.UTC)
	uc := IngestTranscript{
		Repo:         repo,
		Publisher:    publisher,
		Now:          func() time.Time { return now },
		CompactAfter: 7 * 24 * time.Hour,
	}

	oldLine := []byte(`{"type":"user","timestamp":"2026-04-01T10:00:00Z","message":{"role":"user","content":"old"}}`)
	uc.Execute(IngestInput{Source: leadSource(), Path: "/tmp/old.jsonl", Lines: [][]byte{oldLine}})

	agent, ok := repo.Get(testSessionID)
	if !ok {
		t.Fatal("agent not stored")
	}
	if !agent.MessagesCompacted || len(agent.Messages) != 0 || agent.TranscriptPath != "/tmp/old.jsonl" {
		t.Fatalf("expected compacted messages with path retained, got compacted=%v len=%d path=%q",
			agent.MessagesCompacted, len(agent.Messages), agent.TranscriptPath)
	}
}

func TestIngestTranscriptKeepsReadingTheFileWhenACompactedAgentResumes(t *testing.T) {
	repo := newFakeRepo()
	now := time.Date(2026, 4, 20, 12, 0, 0, 0, time.UTC)
	uc := IngestTranscript{Repo: repo, Publisher: &fakePublisher{}, Now: func() time.Time { return now }, CompactAfter: 7 * 24 * time.Hour}
	oldLine := []byte(`{"type":"user","timestamp":"2026-04-01T10:00:00Z","message":{"role":"user","content":"old"}}`)
	newLine := []byte(`{"type":"user","timestamp":"2026-04-20T11:59:00Z","message":{"role":"user","content":"back"}}`)
	uc.Execute(IngestInput{Source: leadSource(), Path: "/tmp/old.jsonl", Lines: [][]byte{oldLine}})

	uc.Execute(IngestInput{Source: leadSource(), Path: "/tmp/old.jsonl", Lines: [][]byte{newLine}})

	resumed, _ := repo.Get(testSessionID)
	if !resumed.MessagesCompacted || len(resumed.Messages) != 1 || resumed.Messages[0].Seq != 2 {
		t.Fatalf("resumed: compacted=%v messages=%+v, want compacted with message 2", resumed.MessagesCompacted, resumed.Messages)
	}

	uc.Execute(IngestInput{Source: leadSource(), Path: "/tmp/old.jsonl", Lines: [][]byte{newLine}, Reset: true})

	if rewritten, _ := repo.Get(testSessionID); rewritten.MessagesCompacted {
		t.Fatal("a rewritten transcript is fully in memory again")
	}
}

func TestIngestTranscriptWorksWithNilNow(t *testing.T) {
	repo := newFakeRepo()
	uc := IngestTranscript{
		Repo:         repo,
		Publisher:    &fakePublisher{},
		CompactAfter: 7 * 24 * time.Hour,
	}

	oldLine := []byte(`{"type":"user","timestamp":"2020-01-01T10:00:00Z","message":{"role":"user","content":"ancient"}}`)
	uc.Execute(IngestInput{Source: leadSource(), Path: "/tmp/ancient.jsonl", Lines: [][]byte{oldLine}})

	agent, ok := repo.Get(testSessionID)
	if !ok || !agent.MessagesCompacted || len(agent.Messages) != 0 {
		t.Fatalf("expected compacted agent with nil Now, got ok=%v compacted=%v len=%d", ok, agent.MessagesCompacted, len(agent.Messages))
	}
}

func TestIngestTranscriptDefersCompactionWhileMoreBatchesRemain(t *testing.T) {
	repo := newFakeRepo()
	now := time.Date(2026, 4, 20, 12, 0, 0, 0, time.UTC)
	uc := IngestTranscript{
		Repo:         repo,
		Publisher:    &fakePublisher{},
		Now:          func() time.Time { return now },
		CompactAfter: 7 * 24 * time.Hour,
	}
	oldLine := []byte(`{"type":"user","timestamp":"2026-04-01T10:00:00Z","message":{"role":"user","content":"old"}}`)
	recentLine := []byte(`{"type":"user","timestamp":"2026-04-20T11:59:00Z","message":{"role":"user","content":"recent"}}`)

	uc.Execute(IngestInput{Source: leadSource(), Path: "/tmp/mixed.jsonl", Lines: [][]byte{oldLine}, More: true})
	uc.Execute(IngestInput{Source: leadSource(), Path: "/tmp/mixed.jsonl", Lines: [][]byte{recentLine}, More: false})

	agent, _ := repo.Get(testSessionID)
	if agent.MessagesCompacted || len(agent.Messages) != 2 {
		t.Fatalf("expected non-compacted agent with 2 messages, got compacted=%v len=%d", agent.MessagesCompacted, len(agent.Messages))
	}
}

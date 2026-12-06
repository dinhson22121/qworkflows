package application

import (
	"slices"
	"testing"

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
			name:     "reset on existing agent recreates it without tokens delta",
			source:   leadSource(),
			seed:     [][]byte{assistantLine("m1", "claude-opus-4")},
			reset:    true,
			lines:    [][]byte{userLine("fresh")},
			wantKind: []EventKind{EventAgentChanged, EventMessage},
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

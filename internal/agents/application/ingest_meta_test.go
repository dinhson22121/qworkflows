package application

import (
	"slices"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

func metaSource() domain.Source {
	return domain.Source{
		Kind:       domain.SourceSubagentMeta,
		ProjectDir: testProjectDir,
		SessionID:  testSessionID,
		AgentID:    testAgentID,
	}
}

func TestIngestMetaExecute(t *testing.T) {
	tests := []struct {
		name      string
		source    domain.Source
		data      []byte
		wantErr   bool
		wantKinds []EventKind
		wantType  string
		wantModel string
		wantDone  bool
	}{
		{
			name:      "valid meta stores type model and finished flag",
			source:    metaSource(),
			data:      []byte(`{"agentType":"qgate-scan","description":"scan repo","model":"claude-opus-4","finished":true}`),
			wantKinds: []EventKind{EventAgentChanged},
			wantType:  "qgate-scan",
			wantModel: "claude-opus-4",
			wantDone:  true,
		},
		{
			name:      "effort model takes precedence over model",
			source:    metaSource(),
			data:      []byte(`{"agentType":"explore","model":"claude-haiku-4","pickedEffortModel":"claude-sonnet-4"}`),
			wantKinds: []EventKind{EventAgentChanged},
			wantType:  "explore",
			wantModel: "claude-sonnet-4",
		},
		{
			name:    "malformed meta returns wrapped error and publishes nothing",
			source:  metaSource(),
			data:    []byte(`{"agentType":`),
			wantErr: true,
		},
		{
			name:   "transcript source is ignored",
			source: subagentSource(),
			data:   []byte(`{"agentType":"explore"}`),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := newFakeRepo()
			publisher := &fakePublisher{}
			uc := IngestMeta{Repo: repo, Publisher: publisher}

			err := uc.Execute(tc.source, tc.data)

			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if got := publisher.kinds(); !slices.Equal(got, tc.wantKinds) {
				t.Fatalf("event kinds = %v, want %v", got, tc.wantKinds)
			}
			if tc.wantKinds == nil {
				return
			}
			agent, found := repo.Get(testAgentID)
			if !found {
				t.Fatalf("agent %q not stored", testAgentID)
			}
			if agent.AgentType != tc.wantType || agent.Model != tc.wantModel || agent.Finished != tc.wantDone {
				t.Fatalf("agent = type %q model %q finished %v, want type %q model %q finished %v",
					agent.AgentType, agent.Model, agent.Finished, tc.wantType, tc.wantModel, tc.wantDone)
			}
			if agent.ParentID != testSessionID {
				t.Fatalf("parent id = %q, want %q", agent.ParentID, testSessionID)
			}
		})
	}
}

func TestIngestMetaKeepsTranscriptMessages(t *testing.T) {
	repo := newFakeRepo()
	IngestTranscript{Repo: repo, Publisher: &fakePublisher{}}.Execute(
		IngestInput{Source: subagentSource(), Lines: [][]byte{userLine("work")}},
	)

	err := IngestMeta{Repo: repo, Publisher: &fakePublisher{}}.Execute(
		metaSource(), []byte(`{"agentType":"explore"}`),
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	agent, _ := repo.Get(testAgentID)
	if len(agent.Messages) != 1 || agent.AgentType != "explore" {
		t.Fatalf("agent messages = %d type = %q, want 1 message and type explore", len(agent.Messages), agent.AgentType)
	}
}

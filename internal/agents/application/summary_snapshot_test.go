package application

import (
	"slices"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

type countingRepo struct {
	*fakeRepo
	gets int
}

func (r *countingRepo) Get(id string) (*domain.Agent, bool) {
	r.gets++
	return r.fakeRepo.Get(id)
}

var snapshotClock = func() time.Time { return testNow }

func TestIngestTranscriptAttachesSummaryToAgentAndTokenEvents(t *testing.T) {
	publisher := &fakePublisher{}
	uc := IngestTranscript{Repo: newFakeRepo(), Publisher: publisher, Resolver: testResolver, Now: snapshotClock}

	uc.Execute(IngestInput{Source: leadSource(), Lines: [][]byte{assistantLine("m1", testModelOpus)}})

	for _, event := range publisher.events {
		wantSummary := event.Kind == EventAgentChanged || event.Kind == EventTokens
		if (event.Summary != nil) != wantSummary {
			t.Fatalf("event %s summary presence = %v, want %v", event.Kind, event.Summary != nil, wantSummary)
		}
	}
	tokens := publisher.events[len(publisher.events)-1]
	if tokens.Kind != EventTokens || tokens.Summary.Tokens.Total() != 15 {
		t.Fatalf("tokens event = %+v, want snapshot with 15 tokens", tokens)
	}
}

func TestIngestMetaAttachesSummarySnapshot(t *testing.T) {
	publisher := &fakePublisher{}
	uc := IngestMeta{Repo: newFakeRepo(), Publisher: publisher, Resolver: testResolver, Now: snapshotClock}

	if err := uc.Execute(metaSource(), []byte(`{"agentType":"qgate-scan"}`)); err != nil {
		t.Fatalf("execute: %v", err)
	}

	if len(publisher.events) != 1 || publisher.events[0].Summary == nil {
		t.Fatalf("events = %+v, want one agent_changed with summary", publisher.events)
	}
	if got := publisher.events[0].Summary.AgentType; got != "qgate-scan" {
		t.Fatalf("summary agent type = %q, want qgate-scan", got)
	}
}

func TestIngestPublishesWithoutRepositoryGets(t *testing.T) {
	repo := &countingRepo{fakeRepo: newFakeRepo()}
	publisher := &fakePublisher{}
	lines := [][]byte{userLine("one"), assistantLine("m1", testModelOpus), userLine("two")}

	IngestTranscript{Repo: repo, Publisher: publisher, Resolver: testResolver}.Execute(
		IngestInput{Source: leadSource(), Lines: lines},
	)

	if repo.gets > len(publisher.events) {
		t.Fatalf("repository gets = %d for %d published events, want at most one per event", repo.gets, len(publisher.events))
	}
	if !slices.Contains(publisher.kinds(), EventTokens) {
		t.Fatalf("expected a tokens event, got %v", publisher.kinds())
	}
}

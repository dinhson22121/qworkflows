package application

import (
	"slices"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

func threeMessageRepo(t *testing.T) *fakeRepo {
	t.Helper()
	repo := newFakeRepo()
	IngestTranscript{Repo: repo, Publisher: &fakePublisher{}}.Execute(IngestInput{
		Source: leadSource(),
		Lines:  [][]byte{userLine("one"), userLine("two"), userLine("three")},
	})
	return repo
}

func seqs(messages []domain.Message) []int64 {
	result := make([]int64, 0, len(messages))
	for _, msg := range messages {
		result = append(result, msg.Seq)
	}
	return result
}

func TestGetAgentMessagesAfterSeq(t *testing.T) {
	tests := []struct {
		name     string
		id       string
		afterSeq int64
		wantOK   bool
		wantSeqs []int64
	}{
		{name: "unknown agent is not found", id: "missing", wantOK: false},
		{name: "zero cursor returns all messages", id: testSessionID, wantOK: true, wantSeqs: []int64{1, 2, 3}},
		{name: "cursor filters older messages", id: testSessionID, afterSeq: 1, wantOK: true, wantSeqs: []int64{2, 3}},
		{name: "cursor past last returns empty", id: testSessionID, afterSeq: 3, wantOK: true, wantSeqs: []int64{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			uc := GetAgent{Repo: threeMessageRepo(t), Resolver: testResolver}

			detail, ok := uc.Execute(tc.id, MessageQuery{AfterSeq: tc.afterSeq}, testNow)

			if ok != tc.wantOK {
				t.Fatalf("found = %v, want %v", ok, tc.wantOK)
			}
			if !ok {
				return
			}
			if got := seqs(detail.Messages); !slices.Equal(got, tc.wantSeqs) {
				t.Fatalf("message seqs = %v, want %v", got, tc.wantSeqs)
			}
			if detail.ID != testSessionID || detail.Kind != string(domain.KindLead) {
				t.Fatalf("summary = id %q kind %q, want lead %q", detail.ID, detail.Kind, testSessionID)
			}
		})
	}
}

func TestGetAgentReturnsSummaryWithTeamAndTokens(t *testing.T) {
	repo := newFakeRepo()
	IngestTranscript{Repo: repo, Publisher: &fakePublisher{}}.Execute(IngestInput{
		Source: subagentSource(),
		Lines:  [][]byte{assistantLine("m1", testModelOpus)},
	})
	IngestMeta{Repo: repo, Publisher: &fakePublisher{}}.Execute(
		metaSource(), []byte(`{"agentType":"qgate-scan"}`),
	)
	uc := GetAgent{Repo: repo, Resolver: testResolver}

	detail, ok := uc.Execute(testAgentID, MessageQuery{}, testNow)

	if !ok {
		t.Fatal("agent not found")
	}
	if detail.Team != domain.TeamQgate || detail.Tokens.Total() != 15 || detail.ParentID != testSessionID {
		t.Fatalf("detail = team %q tokens %d parent %q, want qgate 15 %q",
			detail.Team, detail.Tokens.Total(), detail.ParentID, testSessionID)
	}
}

func TestGetAgentLimitKeepsLatestMessagesInAscendingOrder(t *testing.T) {
	tests := []struct {
		name     string
		query    MessageQuery
		wantSeqs []int64
	}{
		{name: "zero limit returns everything", query: MessageQuery{}, wantSeqs: []int64{1, 2, 3}},
		{name: "limit keeps the last messages", query: MessageQuery{Limit: 2}, wantSeqs: []int64{2, 3}},
		{name: "limit above count returns everything", query: MessageQuery{Limit: 5}, wantSeqs: []int64{1, 2, 3}},
		{name: "limit applies after the cursor", query: MessageQuery{AfterSeq: 1, Limit: 1}, wantSeqs: []int64{3}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			uc := GetAgent{Repo: threeMessageRepo(t), Resolver: testResolver}

			detail, ok := uc.Execute(testSessionID, tc.query, testNow)

			if !ok {
				t.Fatal("agent not found")
			}
			if got := seqs(detail.Messages); !slices.Equal(got, tc.wantSeqs) {
				t.Fatalf("message seqs = %v, want %v", got, tc.wantSeqs)
			}
		})
	}
}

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

func TestGetAgentLimitReturnsOldestMessagesAfterCursor(t *testing.T) {
	tests := []struct {
		name      string
		query     MessageQuery
		wantSeqs  []int64
		wantMore  bool
		wantAfter int64
	}{
		{name: "zero limit returns everything", query: MessageQuery{}, wantSeqs: []int64{1, 2, 3}, wantAfter: 3},
		{name: "limit keeps the oldest messages", query: MessageQuery{Limit: 2}, wantSeqs: []int64{1, 2}, wantMore: true, wantAfter: 2},
		{name: "limit above count returns everything", query: MessageQuery{Limit: 5}, wantSeqs: []int64{1, 2, 3}, wantAfter: 3},
		{name: "limit applies after the cursor", query: MessageQuery{AfterSeq: 1, Limit: 1}, wantSeqs: []int64{2}, wantMore: true, wantAfter: 2},
		{name: "cursor past last returns empty and keeps cursor", query: MessageQuery{AfterSeq: 3, Limit: 2}, wantSeqs: []int64{}, wantAfter: 3},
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
			if detail.HasMore != tc.wantMore || detail.NextAfter != tc.wantAfter {
				t.Fatalf("hasMore = %v nextAfter = %d, want %v %d", detail.HasMore, detail.NextAfter, tc.wantMore, tc.wantAfter)
			}
		})
	}
}

func TestGetAgentPagingForwardSkipsNoMessages(t *testing.T) {
	const total = 1200
	const pageLimit = 500
	repo := repoWithSeededMessages(total)
	uc := GetAgent{Repo: repo, Resolver: testResolver}
	var collected []int64
	var after int64

	for {
		detail, ok := uc.Execute(testSessionID, MessageQuery{AfterSeq: after, Limit: pageLimit}, testNow)

		if !ok {
			t.Fatal("agent not found")
		}
		collected = append(collected, seqs(detail.Messages)...)
		after = detail.NextAfter
		if !detail.HasMore {
			break
		}
	}

	if len(collected) != total {
		t.Fatalf("collected %d messages, want %d", len(collected), total)
	}
	for i, seq := range collected {
		if seq != int64(i+1) {
			t.Fatalf("collected[%d] = %d, want %d", i, seq, i+1)
		}
	}
}

func TestGetAgentTailReturnsLastMessagesAscending(t *testing.T) {
	tests := []struct {
		name      string
		limit     int
		wantSeqs  []int64
		wantMore  bool
		wantAfter int64
	}{
		{name: "tail keeps the newest messages", limit: 2, wantSeqs: []int64{2, 3}, wantMore: true, wantAfter: 3},
		{name: "tail above count returns everything", limit: 5, wantSeqs: []int64{1, 2, 3}, wantAfter: 3},
		{name: "tail of one returns the newest", limit: 1, wantSeqs: []int64{3}, wantMore: true, wantAfter: 3},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			uc := GetAgent{Repo: threeMessageRepo(t), Resolver: testResolver}

			detail, ok := uc.Execute(testSessionID, MessageQuery{Limit: tc.limit, Tail: true}, testNow)

			if !ok {
				t.Fatal("agent not found")
			}
			if got := seqs(detail.Messages); !slices.Equal(got, tc.wantSeqs) {
				t.Fatalf("message seqs = %v, want %v", got, tc.wantSeqs)
			}
			if detail.HasMore != tc.wantMore || detail.NextAfter != tc.wantAfter {
				t.Fatalf("hasMore = %v nextAfter = %d, want %v %d", detail.HasMore, detail.NextAfter, tc.wantMore, tc.wantAfter)
			}
		})
	}
}

func TestGetAgentTailOfEmptyAgentHasNoCursor(t *testing.T) {
	repo := newFakeRepo()
	IngestTranscript{Repo: repo, Publisher: &fakePublisher{}}.Execute(IngestInput{
		Source: leadSource(),
		Lines:  [][]byte{userLine("only")},
	})
	uc := GetAgent{Repo: repo, Resolver: testResolver}

	detail, ok := uc.Execute(testSessionID, MessageQuery{AfterSeq: 1, Limit: 5}, testNow)
	tail, _ := uc.Execute(testSessionID, MessageQuery{Limit: 5, Tail: true}, testNow)

	if !ok || len(detail.Messages) != 0 || detail.NextAfter != 1 {
		t.Fatalf("after page = %+v, want empty with cursor 1", detail)
	}
	if got := seqs(tail.Messages); !slices.Equal(got, []int64{1}) || tail.HasMore {
		t.Fatalf("tail = seqs %v hasMore %v, want [1] false", got, tail.HasMore)
	}
}

func TestGetAgentZeroValueResolverFallsBackToOther(t *testing.T) {
	repo := newFakeRepo()
	IngestTranscript{Repo: repo, Publisher: &fakePublisher{}}.Execute(IngestInput{
		Source: subagentSource(),
		Lines:  [][]byte{assistantLine("m1", testModelOpus)},
	})
	IngestMeta{Repo: repo, Publisher: &fakePublisher{}}.Execute(
		metaSource(), []byte(`{"agentType":"qgate-scan"}`),
	)
	uc := GetAgent{Repo: repo}

	detail, ok := uc.Execute(testAgentID, MessageQuery{}, testNow)

	if !ok {
		t.Fatal("agent not found")
	}
	if detail.Team != domain.TeamOther {
		t.Fatalf("team = %q, want %q", detail.Team, domain.TeamOther)
	}
}

func repoWithSeededMessages(count int) *fakeRepo {
	messages := make([]domain.Message, 0, count)
	for seq := 1; seq <= count; seq++ {
		messages = append(messages, domain.Message{Seq: int64(seq), Role: domain.RoleUser, Text: "m"})
	}
	agent := domain.NewLead(testSessionID, testProjectDir)
	agent.Messages = messages
	repo := newFakeRepo()
	repo.agents[testSessionID] = agent
	return repo
}

package application

import (
	"errors"
	"slices"
	"testing"
	"time"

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
			uc := GetAgent{Repo: threeMessageRepo(t)}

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
		metaSource(), []byte(`{"agentType":"qa-scan"}`),
	)
	uc := GetAgent{Repo: repo}

	detail, ok := uc.Execute(testAgentID, MessageQuery{}, testNow)

	if !ok {
		t.Fatal("agent not found")
	}
	if detail.Tokens.Total() != 15 || detail.ParentID != testSessionID {
		t.Fatalf("detail = tokens %d parent %q, want 15 %q",
			detail.Tokens.Total(), detail.ParentID, testSessionID)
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
			uc := GetAgent{Repo: threeMessageRepo(t)}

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
	uc := GetAgent{Repo: repo}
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
			uc := GetAgent{Repo: threeMessageRepo(t)}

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
	uc := GetAgent{Repo: repo}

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
		metaSource(), []byte(`{"agentType":"qa-scan"}`),
	)
	uc := GetAgent{Repo: repo}

	detail, ok := uc.Execute(testAgentID, MessageQuery{}, testNow)

	if !ok || detail.AgentType != "qa-scan" {
		t.Fatalf("agent type = %q (found %v), want qa-scan", detail.AgentType, ok)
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

type fakeTranscriptLoader struct {
	messages []domain.Message
	gotPath  string
	sandbox  string
	calls    int
	err      error
}

func (f *fakeTranscriptLoader) LoadMessages(sandbox, path string) ([]domain.Message, error) {
	f.sandbox = sandbox
	f.gotPath = path
	f.calls++
	return f.messages, f.err
}

func TestGetAgentLazyLoadsCompactedMessagesFromFile(t *testing.T) {
	agent := domain.NewLead(testSessionID, testProjectDir)
	agent.Sandbox = "box"
	agent.TranscriptPath = "/tmp/old.jsonl"
	agent.CompactMessages()
	repo := newFakeRepo()
	repo.agents[testSessionID] = agent

	loader := &fakeTranscriptLoader{
		messages: []domain.Message{{Seq: 1, Role: domain.RoleUser, Text: "reloaded"}},
	}
	uc := GetAgent{Repo: repo, Loader: loader}

	detail, ok := uc.Execute(testSessionID, MessageQuery{Tail: true, Limit: 10}, testNow)
	if !ok {
		t.Fatal("agent not found")
	}
	if loader.gotPath != "/tmp/old.jsonl" || loader.sandbox != "box" {
		t.Fatalf("loaded %q from sandbox %q, want /tmp/old.jsonl from box", loader.gotPath, loader.sandbox)
	}
	if len(detail.Messages) != 1 || detail.Messages[0].Text != "reloaded" {
		t.Fatalf("messages = %+v, want reloaded message", detail.Messages)
	}
}

func TestGetAgentReadsACompactedAgentOnlyWhenMessagesAreNeeded(t *testing.T) {
	line := []byte(`{"type":"user","timestamp":"2026-04-01T10:00:00Z","message":{"role":"user","content":"hello"}}`)
	loaded := []domain.Message{{Seq: 1, Text: "one"}, {Seq: 2, Text: "two"}}
	cases := map[string]struct {
		query       MessageQuery
		err         error
		calls       int
		seqs        []int64
		unavailable bool
	}{
		"loaded messages end at the last known number": {query: MessageQuery{Tail: true, Limit: 10}, calls: 1, seqs: []int64{2, 3}},
		"an up to date reader needs no file":           {query: MessageQuery{AfterSeq: 3}},
		"an unreadable file is reported":               {query: MessageQuery{Tail: true, Limit: 10}, err: errors.New("gone"), calls: 1, unavailable: true},
	}
	for name, tt := range cases {
		t.Run(name, func(t *testing.T) {
			repo := newFakeRepo()
			ingest := IngestTranscript{Repo: repo, Publisher: &fakePublisher{}, Now: func() time.Time { return testNow }}
			ingest.Execute(IngestInput{Source: leadSource(), Path: "/tmp/a.jsonl", Lines: [][]byte{line, line, line}})
			repo.agents[testSessionID].CompactMessages()
			loader := &fakeTranscriptLoader{messages: loaded, err: tt.err}

			detail, _ := GetAgent{Repo: repo, Loader: loader}.Execute(testSessionID, tt.query, testNow)

			var seqs []int64
			for _, msg := range detail.Messages {
				seqs = append(seqs, msg.Seq)
			}
			if loader.calls != tt.calls || !slices.Equal(seqs, tt.seqs) || detail.HistoryUnavailable != tt.unavailable {
				t.Errorf("calls=%d seqs=%v unavailable=%v, want %d %v %v", loader.calls, seqs, detail.HistoryUnavailable, tt.calls, tt.seqs, tt.unavailable)
			}
		})
	}
}

func TestAlignSeqIgnoresALineTheTailerHasNotReadYet(t *testing.T) {
	loaded := []domain.Message{{Seq: 1}, {Seq: 2}, {Seq: 3, Unterminated: true}}

	if got := seqs(alignSeq(loaded, 12)); !slices.Equal(got, []int64{11, 12, 13}) {
		t.Fatalf("seqs = %v", got)
	}
}

package application

import (
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

func TestIngestTranscriptCompactOnlyMatchesFullIngest(t *testing.T) {
	lines := [][]byte{
		[]byte(`{"type":"user","cwd":"/proj","timestamp":"2026-12-01T10:00:00Z","message":{"role":"user","content":"hello"}}`),
		[]byte(`{"type":"assistant","cwd":"/proj","timestamp":"2026-12-01T10:00:05Z","message":{"id":"m1","model":"claude-sonnet-5-5","stop_reason":"end_turn","content":[{"type":"text","text":"reply text"}],"usage":{"input_tokens":100,"output_tokens":40}}}`),
	}
	now := func() time.Time { return time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC) }
	src := domain.Source{Kind: domain.SourceMain, SessionID: "s1", ProjectDir: "-proj"}

	fullRepo := newFakeRepo()
	fullUC := IngestTranscript{Repo: fullRepo, Publisher: &fakePublisher{}, Now: now, CompactAfter: 7 * 24 * time.Hour}
	fullUC.Execute(IngestInput{Source: src, Path: "/tmp/s1.jsonl", Lines: lines})

	compactRepo := newFakeRepo()
	compactUC := IngestTranscript{Repo: compactRepo, Publisher: &fakePublisher{}, Now: now, CompactAfter: 7 * 24 * time.Hour}
	compactUC.Execute(IngestInput{Source: src, Path: "/tmp/s1.jsonl", Lines: lines, CompactOnly: true})

	want, _ := fullRepo.Get("s1")
	got, _ := compactRepo.Get("s1")
	if got.TotalTokens() != want.TotalTokens() || got.LastSeq() != want.LastSeq() || got.Model != want.Model {
		t.Fatalf("got=%+v/%d/%s want=%+v/%d/%s", got.TotalTokens(), got.LastSeq(), got.Model, want.TotalTokens(), want.LastSeq(), want.Model)
	}
	if !got.MessagesCompacted || len(got.Messages) != 0 {
		t.Fatalf("expected compacted messages, got compacted=%v len=%d", got.MessagesCompacted, len(got.Messages))
	}
}

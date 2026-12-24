package infrastructure

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

func TestFileTranscriptLoaderReadsMessagesFromDisk(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session.jsonl")
	content := `{"type":"user","timestamp":"2026-04-01T10:00:00Z","message":{"role":"user","content":"hello"}}` + "\n" +
		`{"type":"assistant","timestamp":"2026-04-01T10:00:05Z","message":{"id":"m1","role":"assistant","model":"claude-opus-4-6","content":[{"type":"text","text":"hi there"}]}}` + "\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write transcript: %v", err)
	}

	msgs, err := FileTranscriptLoader{}.LoadMessages("", path)
	if err != nil {
		t.Fatalf("LoadMessages: %v", err)
	}
	if len(msgs) != 2 || msgs[0].Text != "hello" || msgs[1].Text != "hi there" {
		t.Fatalf("messages = %+v", msgs)
	}
}

func TestFileTranscriptLoaderStreamsLongLinesAndIgnoresPartialTail(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "big.jsonl")
	longText := strings.Repeat("a", readBufferBytes*2)
	content := `{"type":"user","timestamp":"2026-04-01T10:00:00Z","message":{"role":"user","content":"` + longText + `"}}` + "\n" +
		`{"type":"assistant","timestamp":"2026-04-01T10:00:05Z","message":{"id":"m1","role":"assistant","model":"claude-opus-4-6","content":[{"type":"text","text":"done"}]}}` + "\n" +
		`{"type":"user","timestamp":"2026-04-01T10:00:10Z","message":{"role":"user","content":"incompl`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write transcript: %v", err)
	}

	msgs, err := FileTranscriptLoader{}.LoadMessages("", path)
	if err != nil {
		t.Fatalf("LoadMessages: %v", err)
	}
	if len(msgs) != 2 || !strings.HasPrefix(msgs[0].Text, "aaaa") || msgs[1].Text != "done" {
		t.Fatalf("got %d messages, first prefix=%q second=%q", len(msgs), msgs[0].Text[:min(8, len(msgs[0].Text))], msgs[len(msgs)-1].Text)
	}
}

func TestFileTranscriptLoaderReadsAFinalLineWithoutALineBreakOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.jsonl")
	line := `{"type":"assistant","timestamp":"2026-04-01T10:00:05Z","message":{"id":"m1","role":"assistant","content":[{"type":"text","text":"hi"}]}}`

	for name, content := range map[string]string{"without a line break": line, "after the line break": line + "\n"} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		msgs, err := FileTranscriptLoader{}.LoadMessages("", path)
		if err != nil || len(msgs) != 1 || msgs[0].Unterminated == strings.HasSuffix(content, "\n") {
			t.Fatalf("%s: messages = %+v, err = %v", name, msgs, err)
		}
	}
}

func TestFileTranscriptLoaderReturnsErrorForMissingFile(t *testing.T) {
	loader := FileTranscriptLoader{}
	if _, err := loader.LoadMessages("", filepath.Join(t.TempDir(), "missing.jsonl")); err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestTailerReadBatchesMatchesSingleRead(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sess-1.jsonl")
	longText := strings.Repeat("x", 400)
	lines := []string{
		`{"type":"user","timestamp":"2026-04-01T10:00:00Z","message":{"role":"user","content":"first"}}`,
		`{"type":"assistant","timestamp":"2026-04-01T10:01:00Z","message":{"id":"m1","role":"assistant","model":"claude-opus-4-6","usage":{"input_tokens":10,"output_tokens":20},"content":[{"type":"text","text":"` + longText + `"}]}}`,
		`{"type":"user","timestamp":"2026-04-02T11:00:00Z","message":{"role":"user","content":"second"}}`,
		`{"type":"assistant","timestamp":"2026-04-02T11:05:00Z","message":{"id":"m2","role":"assistant","model":"claude-opus-4-6","usage":{"input_tokens":30,"output_tokens":40},"content":[{"type":"text","text":"reply"}]}}`,
	}
	partial := `{"type":"user","timestamp":"2026-04-02T11:10:00Z","message":{"role":"user","content":"tail"}}`
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"+partial), 0o600); err != nil {
		t.Fatalf("write transcript: %v", err)
	}

	now := time.Date(2026, 4, 2, 12, 0, 0, 0, time.UTC)
	source := domain.Source{Kind: domain.SourceMain, ProjectDir: "-proj", SessionID: "sess-1"}
	single := ingestWholeFile(t, path, source, now)
	batched, batchCount, resets := ingestBatchedFile(t, path, source, now, 200)

	if batchCount < 3 {
		t.Fatalf("batchCount = %d, want at least 3", batchCount)
	}
	for i, r := range resets {
		if r {
			t.Fatalf("batch %d reported unexpected reset", i)
		}
	}
	assertAgentsEqual(t, batched, single, now)
}

func TestTailerReadBatchesResetsOnlyFirstBatchAndLeavesPartialTail(t *testing.T) {
	path := writeTemp(t, "sess.jsonl", strings.Repeat("old", 100)+"\n")
	tailer := NewTailer()
	mustRead(t, tailer, path)
	if err := os.Truncate(path, 0); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	appendFile(t, path, strings.Repeat("a", 50)+"\n"+strings.Repeat("b", 50)+"\npartial")

	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	var resets []bool
	var got []string
	if err := tailer.ReadBatches(path, file, 40, func(lines [][]byte, reset, _ bool) {
		resets = append(resets, reset)
		for _, l := range lines {
			got = append(got, string(l))
		}
	}); err != nil {
		t.Fatalf("ReadBatches: %v", err)
	}
	if len(resets) != 2 || !resets[0] || resets[1] {
		t.Fatalf("resets = %v, want [true false]", resets)
	}
	if len(got) != 2 {
		t.Fatalf("got %d lines, want 2 complete lines", len(got))
	}

	appendFile(t, path, "-end\n")
	tailLines, reset := mustRead(t, tailer, path)
	assertLines(t, tailLines, []string{"partial-end"})
	if reset {
		t.Fatal("completing partial line must not reset")
	}
}

func ingestWholeFile(t *testing.T, path string, source domain.Source, now time.Time) *domain.Agent {
	t.Helper()
	repo := NewMemoryRepository()
	uc := application.IngestTranscript{Repo: repo, Publisher: NewBroker(16, 16), Now: func() time.Time { return now }, CompactAfter: 7 * 24 * time.Hour}
	lines, reset, err := readTail(t, NewTailer(), path)
	if err != nil {
		t.Fatal(err)
	}
	uc.Execute(application.IngestInput{Source: source, Path: path, Lines: lines, Reset: reset})
	agent, _ := repo.Get(source.SessionID)
	return agent
}

func ingestBatchedFile(t *testing.T, path string, source domain.Source, now time.Time, batchBytes int) (*domain.Agent, int, []bool) {
	t.Helper()
	repo := NewMemoryRepository()
	uc := application.IngestTranscript{Repo: repo, Publisher: NewBroker(16, 16), Now: func() time.Time { return now }, CompactAfter: 7 * 24 * time.Hour}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var count int
	var resets []bool
	if err := NewTailer().ReadBatches(path, file, batchBytes, func(lines [][]byte, reset, more bool) {
		count++
		resets = append(resets, reset)
		uc.Execute(application.IngestInput{Source: source, Path: path, Lines: lines, Reset: reset, More: more})
	}); err != nil {
		t.Fatal(err)
	}
	agent, _ := repo.Get(source.SessionID)
	return agent, count, resets
}

func assertAgentsEqual(t *testing.T, got, want *domain.Agent, now time.Time) {
	t.Helper()
	if !reflect.DeepEqual(got.Messages, want.Messages) {
		t.Fatalf("messages differ:\ngot:  %+v\nwant: %+v", got.Messages, want.Messages)
	}
	if got.TotalTokens() != want.TotalTokens() {
		t.Fatalf("tokens = %+v, want %+v", got.TotalTokens(), want.TotalTokens())
	}
	if !reflect.DeepEqual(got.UsageByLocalDay(now.Location()), want.UsageByLocalDay(now.Location())) {
		t.Fatalf("usage by day differs")
	}
	if got.MessagesCompacted != want.MessagesCompacted {
		t.Fatalf("compacted = %v, want %v", got.MessagesCompacted, want.MessagesCompacted)
	}
}

func TestWatcherLogsATranscriptItCannotRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.jsonl")
	appendFile(t, path, "{}\n")
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	var logged int
	watcher := &Watcher{Tailer: NewTailer(), Logf: func(string, ...any) { logged++ }}

	watcher.ingestTranscript(domain.Source{Kind: domain.SourceMain, SessionID: "s"}, path, file)

	if logged != 1 {
		t.Fatalf("logged %d messages, want 1", logged)
	}
}

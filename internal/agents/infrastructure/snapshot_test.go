package infrastructure

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

type countingIngestor struct {
	inner TranscriptIngestor
	calls int
	lines int
}

func (c *countingIngestor) Execute(in application.IngestInput) {
	c.calls++
	c.lines += len(in.Lines)
	c.inner.Execute(in)
}

func sampleMidnightTranscript(secret string) string {
	return strings.Join([]string{
		`{"type":"user","cwd":"/Users/dev/proj","gitBranch":"feat/` + secret + `","timestamp":"2026-12-24T23:58:00Z","message":{"role":"user","content":"run with ` + secret + `\nRAW_UNIQUE_BODY_1"}}`,
		`{"type":"assistant","cwd":"/Users/dev/proj","gitBranch":"feat/` + secret + `","timestamp":"2026-12-24T23:59:00Z","message":{"id":"m1","model":"claude-sonnet-5-5","stop_reason":"tool_use","content":[{"type":"tool_use","id":"tu1","name":"Bash","input":{"command":"curl -u admin:` + secret + ` https://example.test"}}],"usage":{"input_tokens":500,"output_tokens":100,"cache_read_input_tokens":50}}}`,
		`{"type":"user","cwd":"/Users/dev/proj","gitBranch":"feat/` + secret + `","timestamp":"2026-12-25T00:02:00Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"tu1","is_error":true,"content":"failed ` + secret + ` RAW_UNIQUE_BODY_2"}]}}`,
		`{"type":"assistant","cwd":"/Users/dev/proj","gitBranch":"feat/` + secret + `","timestamp":"2026-12-25T00:03:00Z","message":{"id":"m2","model":"claude-opus-5-6","stop_reason":"end_turn","content":[{"type":"text","text":"done ` + secret + ` RAW_UNIQUE_BODY_3"}],"usage":{"input_tokens":800,"output_tokens":200}}}`,
	}, "\n") + "\n"
}

func assertSnapshotAgentsEqual(t *testing.T, got, want *domain.Agent, now time.Time) {
	t.Helper()
	if got.ID != want.ID || got.Kind != want.Kind || got.ParentID != want.ParentID || got.Project != want.Project || got.Cwd != want.Cwd || got.Branch != want.Branch || got.Model != want.Model || got.AgentType != want.AgentType || got.Description != want.Description || got.Finished != want.Finished {
		t.Fatalf("identity mismatch:\ngot =%+v\nwant=%+v", got, want)
	}
	if !got.FirstSeen.Equal(want.FirstSeen) || !got.LastActivity.Equal(want.LastActivity) || !got.LastFailureAt.Equal(want.LastFailureAt) {
		t.Fatalf("timestamps mismatch: got=(%v,%v,%v) want=(%v,%v,%v)", got.FirstSeen, got.LastActivity, got.LastFailureAt, want.FirstSeen, want.LastActivity, want.LastFailureAt)
	}
	if got.TotalTokens() != want.TotalTokens() || got.IsPartial() != want.IsPartial() || got.LastSeq() != want.LastSeq() {
		t.Fatalf("totals/seq mismatch: got=%+v/%v/%d want=%+v/%v/%d", got.TotalTokens(), got.IsPartial(), got.LastSeq(), want.TotalTokens(), want.IsPartial(), want.LastSeq())
	}
	if got.Status(now) != want.Status(now) || got.Activity() != want.Activity() {
		t.Fatalf("status/activity mismatch: got=%v/%+v want=%v/%+v", got.Status(now), got.Activity(), want.Status(now), want.Activity())
	}
	gotDays := got.UsageByLocalDay(time.UTC)
	wantDays := want.UsageByLocalDay(time.UTC)
	if len(gotDays) != len(wantDays) {
		t.Fatalf("days len=%d want=%d", len(gotDays), len(wantDays))
	}
	for day, wantUsage := range wantDays {
		if !maps.Equal(gotDays[day], wantUsage) {
			t.Fatalf("day %s usage=%+v want=%+v", day, gotDays[day], wantUsage)
		}
	}
}

func runSnapshotScan(t *testing.T, root, snapPath string, now time.Time) (*MemoryRepository, *countingIngestor, *recorder) {
	t.Helper()
	repo := NewMemoryRepository()
	broker := NewBroker(64, 64)
	rec := &recorder{}
	store := &FileSnapshotStore{Path: snapPath, Logf: rec.logf}
	coord := NewSnapshotCoordinator(store, repo, time.Minute, func() time.Time { return now }, rec.logf)
	ingestor := &countingIngestor{
		inner: application.IngestTranscript{Repo: repo, Publisher: broker, Now: func() time.Time { return now }, CompactAfter: 7 * 24 * time.Hour},
	}
	w := &Watcher{
		Root:        root,
		Transcripts: ingestor,
		Meta:        application.IngestMeta{Repo: repo, Publisher: broker, Now: func() time.Time { return now }},
		Tailer:      NewTailer(),
		Snapshots:   coord,
		Restore:     application.RestoreSnapshot{Repo: repo, Publisher: broker, Now: func() time.Time { return now }},
		Now:         func() time.Time { return now },
		Logf:        rec.logf,
	}
	w.ingestTree(context.Background(), root)
	if err := coord.SaveNow(); err != nil {
		t.Fatalf("SaveNow: %v", err)
	}
	return repo, ingestor, rec
}

func TestSnapshotRoundTripUnchangedAndNoSecrets(t *testing.T) {
	root := t.TempDir()
	snapPath := filepath.Join(t.TempDir(), "agents-snapshot.json")
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	secret := "sk_" + "live_" + strings.Repeat("a", 24)
	writeFixture(t, filepath.Join(root, testProject, "sess-1.jsonl"), sampleMidnightTranscript(secret))

	coldRepo, coldIngest, _ := runSnapshotScan(t, root, snapPath, now)
	if coldIngest.calls == 0 {
		t.Fatal("cold scan must ingest transcript")
	}

	info, err := os.Stat(snapPath)
	if err != nil {
		t.Fatalf("stat snapshot: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("snapshot perm = %o, want 0600", perm)
	}
	raw, err := os.ReadFile(snapPath)
	if err != nil {
		t.Fatalf("read snapshot: %v", err)
	}
	for _, forbidden := range []string{secret, "RAW_UNIQUE_BODY_1", "RAW_UNIQUE_BODY_2", "RAW_UNIQUE_BODY_3"} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatalf("snapshot leaked %q", forbidden)
		}
	}

	warmRepo, warmIngest, _ := runSnapshotScan(t, root, snapPath, now)
	if warmIngest.calls != 0 {
		t.Fatalf("warm unchanged scan ingested %d batches, want 0", warmIngest.calls)
	}
	want, _ := coldRepo.Get("sess-1")
	got, ok := warmRepo.Get("sess-1")
	if !ok {
		t.Fatal("restored agent missing")
	}
	assertSnapshotAgentsEqual(t, got, want, now)
}

func TestSnapshotGrownFileReadsOnlyAppendedTail(t *testing.T) {
	root := t.TempDir()
	snapPath := filepath.Join(t.TempDir(), "agents-snapshot.json")
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(root, testProject, "sess-1.jsonl")
	writeFixture(t, path, sampleMidnightTranscript("tok_"+strings.Repeat("b", 12)))

	_, _, _ = runSnapshotScan(t, root, snapPath, now)

	appended := `{"type":"assistant","cwd":"/Users/dev/proj","timestamp":"2026-12-25T01:00:00Z","message":{"id":"m3","model":"claude-opus-5-6","stop_reason":"end_turn","content":[{"type":"text","text":"tail"}],"usage":{"input_tokens":200,"output_tokens":50}}}` + "\n"
	appendFile(t, path, appended)

	warmRepo, warmIngest, _ := runSnapshotScan(t, root, snapPath, now)
	if warmIngest.lines != 1 {
		t.Fatalf("grown scan read %d lines, want 1", warmIngest.lines)
	}

	freshRepo, _, _ := runSnapshotScan(t, root, filepath.Join(t.TempDir(), "fresh.json"), now)
	want, _ := freshRepo.Get("sess-1")
	got, _ := warmRepo.Get("sess-1")
	assertSnapshotAgentsEqual(t, got, want, now)
}

func TestSnapshotShrunkAndReplacedFilesRereadFromStart(t *testing.T) {
	root := t.TempDir()
	snapPath := filepath.Join(t.TempDir(), "agents-snapshot.json")
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(root, testProject, "sess-1.jsonl")
	initial := `{"type":"assistant","cwd":"/proj","timestamp":"2026-12-25T00:01:00Z","message":{"id":"m1","model":"claude-opus-5-6","stop_reason":"end_turn","content":[{"type":"text","text":"aaaa"}],"usage":{"input_tokens":100,"output_tokens":10}}}` + "\n"
	writeFixture(t, path, initial)
	_, _, _ = runSnapshotScan(t, root, snapPath, now)

	replaced := `{"type":"assistant","cwd":"/proj","timestamp":"2026-12-25T00:01:00Z","message":{"id":"m1","model":"claude-opus-5-6","stop_reason":"end_turn","content":[{"type":"text","text":"bbbb"}],"usage":{"input_tokens":999,"output_tokens":10}}}` + "\n"
	if err := os.WriteFile(path, []byte(replaced), 0o600); err != nil {
		t.Fatal(err)
	}
	repo, ingest, _ := runSnapshotScan(t, root, snapPath, now)
	if ingest.lines != 1 {
		t.Fatalf("replaced file read %d lines, want 1", ingest.lines)
	}
	agent, _ := repo.Get("sess-1")
	if agent.TotalTokens().Input != 999 {
		t.Fatalf("replaced file input tokens = %d, want 999", agent.TotalTokens().Input)
	}

	shrunk := `{"type":"assistant","cwd":"/proj","timestamp":"2026-12-25T00:02:00Z","message":{"id":"m2","model":"claude-opus-5-6","stop_reason":"end_turn","content":[{"type":"text","text":"c"}],"usage":{"input_tokens":42,"output_tokens":1}}}` + "\n"
	if err := os.WriteFile(path, []byte(shrunk), 0o600); err != nil {
		t.Fatal(err)
	}
	repo, ingest, _ = runSnapshotScan(t, root, snapPath, now)
	if ingest.lines != 1 {
		t.Fatalf("shrunk file read %d lines, want 1", ingest.lines)
	}
	agent, _ = repo.Get("sess-1")
	if agent.TotalTokens().Input != 42 {
		t.Fatalf("shrunk file input tokens = %d, want 42", agent.TotalTokens().Input)
	}
}

func TestSnapshotCorruptAndOldVersionsIgnoredWithOneLogLine(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	writeFixture(t, filepath.Join(root, testProject, "sess-1.jsonl"), sampleMidnightTranscript("tok_"+strings.Repeat("c", 12)))

	cases := []struct {
		name string
		body string
	}{
		{"corrupt", "{not valid json"},
		{"old-state-version", fmt.Sprintf(`{"state_version":0,"filter_version":%d,"files":{}}`, domain.RedactVersion)},
		{"old-filter-version", fmt.Sprintf(`{"state_version":%d,"filter_version":0,"files":{}}`, application.SnapshotStateVersion)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snapPath := filepath.Join(t.TempDir(), "snap.json")
			if err := os.WriteFile(snapPath, []byte(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			_, ingest, rec := runSnapshotScan(t, root, snapPath, now)
			if ingest.calls == 0 {
				t.Fatalf("%s must re-read transcript", tc.name)
			}
			if logs := rec.logLines(); len(logs) != 1 {
				t.Fatalf("%s log count = %d (%v), want 1", tc.name, len(logs), logs)
			}
		})
	}
}

func TestFileSnapshotStoreBoundsSizeByDroppingOldest(t *testing.T) {
	snapPath := filepath.Join(t.TempDir(), "bounded.json")
	store := &FileSnapshotStore{Path: snapPath, MaxBytes: 900}
	snap := application.Snapshot{Files: map[string]application.FileSnapshot{}}
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for i := range 10 {
		path := fmt.Sprintf("/tmp/sess-%02d.jsonl", i)
		snap.Files[path] = application.FileSnapshot{
			Path:   path,
			Offset: 100,
			Size:   100,
			Agent:  domain.AgentSnapshot{ID: fmt.Sprintf("s%02d", i), LastActivity: base.Add(time.Duration(i) * time.Hour)},
		}
	}
	if err := store.Save(snap); err != nil {
		t.Fatalf("Save: %v", err)
	}
	raw, err := os.ReadFile(snapPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) > 900 {
		t.Fatalf("snapshot size = %d, want <= 900", len(raw))
	}
	var decoded application.Snapshot
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if _, ok := decoded.Files["/tmp/sess-09.jsonl"]; !ok {
		t.Fatalf("newest entry was dropped: %v", decoded.Files)
	}
	if _, ok := decoded.Files["/tmp/sess-00.jsonl"]; ok {
		t.Fatalf("oldest entry should have been dropped")
	}
}

func TestSnapshotSummaryMatchesAcrossMidnightAndPriceChanges(t *testing.T) {
	root := t.TempDir()
	snapPath := filepath.Join(t.TempDir(), "midnight.json")
	beforeMidnight := time.Date(2026, 12, 24, 23, 59, 30, 0, time.UTC)
	afterMidnight := time.Date(2026, 12, 25, 0, 5, 0, 0, time.UTC)
	writeFixture(t, filepath.Join(root, testProject, "sess-1.jsonl"), sampleMidnightTranscript("tok_"+strings.Repeat("d", 12)))

	coldRepo, _, _ := runSnapshotScan(t, root, snapPath, beforeMidnight)
	warmRepo, _, _ := runSnapshotScan(t, root, snapPath, afterMidnight)

	want, _ := coldRepo.Get("sess-1")
	got, _ := warmRepo.Get("sess-1")
	for _, ts := range []time.Time{beforeMidnight, afterMidnight} {
		wantSum := application.Summarize(want, ts)
		gotSum := application.Summarize(got, ts)
		if !maps.Equal(gotSum.Usage, wantSum.Usage) || !maps.Equal(gotSum.UsageToday, wantSum.UsageToday) || !maps.Equal(gotSum.UsageWeek, wantSum.UsageWeek) {
			t.Fatalf("at %v summary usage mismatch: got=%+v want=%+v", ts, gotSum, wantSum)
		}
	}
}

func TestSnapshotCoordinatorSavesOnCleanStop(t *testing.T) {
	snapPath := filepath.Join(t.TempDir(), "stop.json")
	repo := NewMemoryRepository()
	repo.Mutate("s1", func() *domain.Agent { return domain.NewLead("s1", "-p") }, func(*domain.Agent) {})
	store := &FileSnapshotStore{Path: snapPath}
	coord := NewSnapshotCoordinator(store, repo, time.Hour, time.Now, nil)
	coord.Record("/tmp/s1.jsonl", "s1", 10, 10, "h", "t")

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		coord.Run(ctx)
	}()
	cancel()
	<-done

	if _, err := os.Stat(snapPath); err != nil {
		t.Fatalf("expected snapshot saved on clean stop: %v", err)
	}
}

func TestSnapshotForgetsDeletedFilesEvenWhenNothingIsLeftToRead(t *testing.T) {
	dir := t.TempDir()
	transcript := filepath.Join(dir, "s1.jsonl")
	if err := os.WriteFile(transcript, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := &FileSnapshotStore{Path: filepath.Join(dir, "snapshot.json")}
	first := NewSnapshotCoordinator(store, nil, time.Hour, time.Now, nil)
	first.RecordSnapshot(transcript, 3, 3, "h", "t", domain.NewLead("s1", "-p").Snapshot())
	if err := first.SaveNow(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(transcript); err != nil {
		t.Fatal(err)
	}

	if err := NewSnapshotCoordinator(store, nil, time.Hour, time.Now, nil).SaveNow(); err != nil {
		t.Fatal(err)
	}

	if saved, _ := store.Load(); len(saved.Files) != 0 {
		t.Fatalf("deleted transcript is still in the snapshot: %v", saved.Files)
	}
}

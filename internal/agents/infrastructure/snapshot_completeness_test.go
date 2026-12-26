package infrastructure

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

func assertAllSummaryFieldsEqual(t *testing.T, label string, got, want application.Summary) {
	t.Helper()
	gv, wv := reflect.ValueOf(got), reflect.ValueOf(want)
	typ := gv.Type()
	for i := range typ.NumField() {
		f := typ.Field(i)
		if !f.IsExported() {
			continue
		}
		if !reflect.DeepEqual(gv.Field(i).Interface(), wv.Field(i).Interface()) {
			t.Fatalf("%s Summary.%s mismatch:\ngot =%#v\nwant=%#v", label, f.Name, gv.Field(i).Interface(), wv.Field(i).Interface())
		}
	}
}

func writeCompletenessFixtures(t *testing.T, claudeRoot, agyRoot string, oldTime time.Time) (string, string) {
	t.Helper()
	leadPath := filepath.Join(claudeRoot, "-work-app", "lead-1.jsonl")
	leadBody := strings.Join([]string{
		`{"type":"user","cwd":"/work/app","gitBranch":"feat/x","timestamp":"2026-12-24T23:55:00Z","message":{"role":"user","content":"Implement complete snapshot parity across all agent fields"}}`,
		`{"type":"attachment","attachment":{"type":"queued_command","commandMode":"prompt","prompt":"Verify queued command survives compact reading and restore"}}`,
		`{"type":"ai-title","aiTitle":"Snapshot parity check"}`,
		`{"type":"assistant","cwd":"/work/app","timestamp":"2026-12-24T23:58:00Z","message":{"id":"m1","model":"claude-sonnet-5-5","stop_reason":"tool_use","content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"go test"}}],"usage":{"input_tokens":400,"output_tokens":80}}}`,
		`{"type":"user","cwd":"/work/app","timestamp":"2026-12-25T00:02:00Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","is_error":true,"content":"failed"}]}}`,
		`{"type":"assistant","cwd":"/work/app","timestamp":"2026-12-25T00:03:00Z","message":{"id":"m2","model":"claude-opus-5-6","stop_reason":"tool_use","content":[{"type":"tool_use","id":"t2","name":"Read","input":{"file_path":"/work/app/main.go"}}],"usage":{"input_tokens":600,"output_tokens":120}}}`,
	}, "\n") + "\n"
	writeFixture(t, leadPath, leadBody)
	setModTime(t, leadPath, oldTime)

	subPath := filepath.Join(claudeRoot, "-work-app", "lead-1", "subagents", "agent-sub1.jsonl")
	metaPath := filepath.Join(claudeRoot, "-work-app", "lead-1", "subagents", "agent-sub1.meta.json")
	writeFixture(t, metaPath, `{"agentType":"worker","description":"check tests","model":"claude-sonnet-5-5"}`)
	writeFixture(t, subPath, `{"type":"assistant","cwd":"/work/app","timestamp":"2026-12-25T00:04:00Z","message":{"id":"sm1","model":"claude-sonnet-5-5","stop_reason":"end_turn","content":[{"type":"text","text":"sub done"}],"usage":{"input_tokens":100,"output_tokens":20}}}`+"\n")
	setModTime(t, subPath, oldTime)

	agyPath := filepath.Join(agyRoot, "agy-1", ".system_generated", "logs", "transcript.jsonl")
	agyBody := `{"step_index":0,"timestamp":"2026-12-25T00:05:00Z","type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"check agy"}]}}` + "\n" +
		`{"step_index":1,"timestamp":"2026-12-25T00:06:00Z","type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"done","model":"gemini-3-pro","usage":{"inputTokens":250,"outputTokens":50}}}` + "\n"
	writeFixture(t, agyPath, agyBody)
	setModTime(t, agyPath, oldTime)
	return leadPath, agyPath
}

func scanAllWatchers(t *testing.T, claudeRoot, agyRoot, snapPath string, now time.Time, compactAfter time.Duration) *MemoryRepository {
	t.Helper()
	repo := NewMemoryRepository()
	broker := NewBroker(128, 128)
	var coord *SnapshotCoordinator
	if snapPath != "" {
		coord = NewSnapshotCoordinator(&FileSnapshotStore{Path: snapPath}, repo, time.Minute, func() time.Time { return now }, nil)
	}
	restore := application.RestoreSnapshot{Repo: repo, Publisher: broker, Now: func() time.Time { return now }}
	claude := &Watcher{
		Root:         claudeRoot,
		Transcripts:  application.IngestTranscript{Repo: repo, Publisher: broker, Now: func() time.Time { return now }, CompactAfter: compactAfter},
		Meta:         application.IngestMeta{Repo: repo, Publisher: broker, Now: func() time.Time { return now }},
		Restore:      restore,
		Snapshots:    coord,
		Tailer:       NewTailer(),
		CompactAfter: compactAfter,
		Now:          func() time.Time { return now },
	}
	agy := &Watcher{
		Root:         agyRoot,
		Classify:     domain.ClassifyAgySource,
		WatchDir:     domain.IsAgyDirWatched,
		Transcripts:  application.IngestTranscript{Repo: repo, Publisher: broker, Now: func() time.Time { return now }, CompactAfter: compactAfter},
		Meta:         application.IngestMeta{Repo: repo, Publisher: broker, Now: func() time.Time { return now }},
		Restore:      restore,
		Snapshots:    coord,
		Tailer:       NewTailer(),
		CompactAfter: compactAfter,
		Now:          func() time.Time { return now },
	}
	claude.ingestTree(context.Background(), claudeRoot)
	agy.ingestTree(context.Background(), agyRoot)
	if coord != nil {
		if err := coord.SaveNow(); err != nil {
			t.Fatalf("SaveNow: %v", err)
		}
	}
	return repo
}

func TestSnapshotReflectCompleteness(t *testing.T) {
	claudeRoot := t.TempDir()
	agyRoot := t.TempDir()
	snapPath := filepath.Join(t.TempDir(), "snap.json")
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	leadPath, _ := writeCompletenessFixtures(t, claudeRoot, agyRoot, now.Add(-10*24*time.Hour))

	fullRepo := scanAllWatchers(t, claudeRoot, agyRoot, "", now, 0)
	compactRepo := scanAllWatchers(t, claudeRoot, agyRoot, snapPath, now, 7*24*time.Hour)
	restoreRepo := scanAllWatchers(t, claudeRoot, agyRoot, snapPath, now, 7*24*time.Hour)

	for _, id := range []string{"lead-1", "agent-sub1", "agy-1"} {
		wantAgent, ok := fullRepo.Get(id)
		if !ok {
			t.Fatalf("missing agent %s in full scan", id)
		}
		wantSum := application.Summarize(wantAgent, now)
		for _, pair := range []struct {
			name string
			repo *MemoryRepository
		}{{"compact", compactRepo}, {"restore", restoreRepo}} {
			gotAgent, ok := pair.repo.Get(id)
			if !ok {
				t.Fatalf("missing agent %s in %s", id, pair.name)
			}
			assertAllSummaryFieldsEqual(t, pair.name+"/"+id, application.Summarize(gotAgent, now), wantSum)
		}
	}

	appendFile(t, leadPath, `{"type":"custom-title","customTitle":"Final renamed lead"}`+"\n"+
		`{"type":"assistant","cwd":"/work/app","timestamp":"2026-12-25T00:10:00Z","message":{"id":"m3","model":"claude-opus-5-6","stop_reason":"end_turn","content":[{"type":"text","text":"all good"}],"usage":{"input_tokens":300,"output_tokens":40}}}`+"\n")
	grownFull := scanAllWatchers(t, claudeRoot, agyRoot, "", now, 0)
	grownRestore := scanAllWatchers(t, claudeRoot, agyRoot, snapPath, now, 7*24*time.Hour)
	wantGrown, _ := grownFull.Get("lead-1")
	gotGrown, _ := grownRestore.Get("lead-1")
	assertAllSummaryFieldsEqual(t, "restore+growth/lead-1", application.Summarize(gotGrown, now), application.Summarize(wantGrown, now))
}

func TestSnapshotConcurrentSaveDoesNotDoubleCountUnkeyedUsage(t *testing.T) {
	root := t.TempDir()
	snapPath := filepath.Join(t.TempDir(), "atomic.json")
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(root, testProject, "sess-unkeyed.jsonl")
	line1 := `{"type":"assistant","cwd":"/proj","timestamp":"2026-12-25T00:01:00Z","message":{"model":"claude-opus-5-6","stop_reason":"end_turn","content":[{"type":"text","text":"one"}],"usage":{"input_tokens":100,"output_tokens":10}}}` + "\n"
	line2 := `{"type":"assistant","cwd":"/proj","timestamp":"2026-12-25T00:02:00Z","message":{"model":"claude-opus-5-6","stop_reason":"end_turn","content":[{"type":"text","text":"two"}],"usage":{"input_tokens":200,"output_tokens":20}}}` + "\n"
	writeFixture(t, path, line1)

	repo := NewMemoryRepository()
	broker := NewBroker(64, 64)
	store := &FileSnapshotStore{Path: snapPath}
	coord := NewSnapshotCoordinator(store, repo, time.Minute, func() time.Time { return now }, nil)
	ingestor := application.IngestTranscript{Repo: repo, Publisher: broker, Now: func() time.Time { return now }}
	w := &Watcher{
		Root:        root,
		Transcripts: ingestor,
		Meta:        application.IngestMeta{Repo: repo, Publisher: broker, Now: func() time.Time { return now }},
		Restore:     application.RestoreSnapshot{Repo: repo, Publisher: broker, Now: func() time.Time { return now }},
		Snapshots:   coord,
		Tailer:      NewTailer(),
		Now:         func() time.Time { return now },
	}
	w.ingestTree(context.Background(), root)

	appendFile(t, path, line2)
	src, _ := domain.ClassifySource(root, path)
	ingestor.Execute(application.IngestInput{Source: src, Path: path, Lines: [][]byte{[]byte(strings.TrimSpace(line2))}})

	if err := coord.SaveNow(); err != nil {
		t.Fatalf("SaveNow: %v", err)
	}

	restartedRepo, _, _ := runSnapshotScan(t, root, snapPath, now)
	got, ok := restartedRepo.Get("sess-unkeyed")
	if !ok {
		t.Fatal("missing agent after restart")
	}
	if got.TotalTokens().Input != 300 || got.TotalTokens().Output != 30 {
		t.Fatalf("tokens after restart = %+v, want input=300 output=30 (double-counted!)", got.TotalTokens())
	}
	_ = os.Remove(snapPath)
}

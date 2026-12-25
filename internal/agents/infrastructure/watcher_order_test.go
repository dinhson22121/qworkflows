package infrastructure

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
)

type orderSink struct {
	onCall func(application.IngestInput)
}

func (s orderSink) Execute(input application.IngestInput) {
	if s.onCall != nil {
		s.onCall(input)
	}
}

func TestWatcherIngestsNewestFirstAndMarksCompactOnly(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)

	oldPath := filepath.Join(root, testProject, "old.jsonl")
	midPath := filepath.Join(root, testProject, "mid.jsonl")
	newPath := filepath.Join(root, testProject, "new.jsonl")
	writeFixture(t, oldPath, "old\n")
	writeFixture(t, midPath, "mid\n")
	writeFixture(t, newPath, "new\n")
	setModTime(t, oldPath, now.Add(-10*24*time.Hour))
	setModTime(t, midPath, now.Add(-2*24*time.Hour))
	setModTime(t, newPath, now.Add(-1*time.Hour))

	var order []string
	compactFlags := map[string]bool{}
	watcher := &Watcher{
		Root:         root,
		Transcripts:  orderSink{onCall: func(in application.IngestInput) { order = append(order, in.Source.SessionID); compactFlags[in.Source.SessionID] = in.CompactOnly }},
		Meta:         metaSink{rec: &recorder{}},
		Tailer:       NewTailer(),
		CompactAfter: 7 * 24 * time.Hour,
		Now:          func() time.Time { return now },
	}
	watcher.ingestTree(context.Background(), root)

	want := []string{"new", "mid", "old"}
	if !slices.Equal(order, want) {
		t.Fatalf("ingest order = %v, want %v", order, want)
	}
	if !compactFlags["old"] || compactFlags["mid"] || compactFlags["new"] {
		t.Fatalf("compact flags = %v, want only old=true", compactFlags)
	}
}

func TestWatcherIngestTreeStopsOnContextCancel(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.jsonl", "b.jsonl", "c.jsonl"} {
		writeFixture(t, filepath.Join(root, testProject, name), "line\n")
	}

	ctx, cancel := context.WithCancel(context.Background())
	var seen int
	watcher := &Watcher{
		Root: root,
		Transcripts: orderSink{onCall: func(application.IngestInput) {
			seen++
			cancel()
		}},
		Meta:   metaSink{rec: &recorder{}},
		Tailer: NewTailer(),
	}
	watcher.ingestTree(ctx, root)

	if seen != 1 {
		t.Fatalf("ingested %d files after cancel, want 1", seen)
	}
}

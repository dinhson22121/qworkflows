package infrastructure

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

const (
	pollInterval   = 10 * time.Millisecond
	pollDeadline   = 3 * time.Second
	kindTranscript = "transcript"
	kindMeta       = "meta"
	testProject    = "-proj"
	testSession    = "sess-1"
	testAgent      = "agent-a"
)

type call struct {
	kind   string
	source domain.Source
	lines  []string
	reset  bool
	data   []byte
}

type recorder struct {
	mu    sync.Mutex
	calls []call
}

func (r *recorder) add(c call) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, c)
}

func (r *recorder) snapshot() []call {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]call(nil), r.calls...)
}

type transcriptSink struct{ rec *recorder }

func (s transcriptSink) Execute(input application.IngestInput) {
	lines := make([]string, 0, len(input.Lines))
	for _, line := range input.Lines {
		lines = append(lines, string(line))
	}
	s.rec.add(call{kind: kindTranscript, source: input.Source, lines: lines, reset: input.Reset})
}

type metaSink struct{ rec *recorder }

func (s metaSink) Execute(source domain.Source, data []byte) error {
	s.rec.add(call{kind: kindMeta, source: source, data: data})
	return nil
}

func newTestWatcher(t *testing.T, root string) (*Watcher, *recorder) {
	t.Helper()
	rec := &recorder{}
	watcher := &Watcher{
		Root:        root,
		Transcripts: transcriptSink{rec: rec},
		Meta:        metaSink{rec: rec},
		Tailer:      NewTailer(),
		Debounce:    pollInterval,
	}
	return watcher, rec
}

func startWatcher(t *testing.T, watcher *Watcher) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- watcher.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Run() error = %v", err)
			}
		case <-time.After(pollDeadline):
			t.Error("Run() did not return after context cancel")
		}
	})
}

func waitFor(t *testing.T, description string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(pollDeadline)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", description)
		}
		time.Sleep(pollInterval)
	}
}

func writeFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	appendFile(t, path, content)
}

func hasTranscriptLine(calls []call, want string) bool {
	for _, c := range calls {
		if c.kind != kindTranscript {
			continue
		}
		for _, line := range c.lines {
			if line == want {
				return true
			}
		}
	}
	return false
}

func countCalls(calls []call, kind string) int {
	count := 0
	for _, c := range calls {
		if c.kind == kind {
			count++
		}
	}
	return count
}

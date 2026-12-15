package infrastructure

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const (
	boxFile = "-work-app/session-1.jsonl"
	lineOne = `{"n":1}`
	lineTwo = `{"n":2}`
)

func startSandboxes(t *testing.T, dir string) *recorder {
	t.Helper()
	rec := &recorder{}
	sandboxes := &SandboxWatchers{
		Dir: dir,
		NewWatcher: func(name, root string) *Watcher {
			watcher, _ := newTestWatcher(t, root)
			watcher.Sandbox = name
			watcher.Transcripts = transcriptSink{rec: rec}
			watcher.Meta = metaSink{rec: rec}
			watcher.Logf = rec.logf
			return watcher
		},
		Interval:    pollInterval,
		RestartWait: pollInterval,
		Logf:        rec.logf,
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		sandboxes.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(pollDeadline):
			t.Error("Run() did not return after context cancel")
		}
	})
	return rec
}

func TestSandboxWatchersReadEachSubfolderAsItsOwnSource(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, filepath.Join(dir, "one", boxFile), lineOne+"\n")
	writeFixture(t, filepath.Join(dir, "two", boxFile), lineTwo+"\n")

	rec := startSandboxes(t, dir)

	waitFor(t, "both sandboxes", func() bool {
		calls := rec.snapshot()
		return hasTranscriptLine(calls, lineOne) && hasTranscriptLine(calls, lineTwo)
	})
	one, _ := findTranscriptCall(rec.snapshot(), lineOne)
	two, _ := findTranscriptCall(rec.snapshot(), lineTwo)
	if one.source.Sandbox != "one" || two.source.Sandbox != "two" || one.source.SessionID == two.source.SessionID {
		t.Fatalf("sources = %+v and %+v", one.source, two.source)
	}
}

func TestSandboxWatchersPickUpFoldersCreatedLater(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sandboxes")
	rec := startSandboxes(t, dir)

	writeFixture(t, filepath.Join(dir, "late", boxFile), lineOne+"\n")

	waitFor(t, "late sandbox", func() bool { return hasTranscriptLine(rec.snapshot(), lineOne) })
	if lines := rec.logLines(); len(lines) != 0 {
		t.Errorf("log = %v, want a missing folder to be silent", lines)
	}
}

func TestSandboxWatchersFollowARecreatedFolder(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, filepath.Join(dir, "one", boxFile), lineOne+"\n")
	rec := startSandboxes(t, dir)
	waitFor(t, "first content", func() bool { return hasTranscriptLine(rec.snapshot(), lineOne) })

	if err := os.RemoveAll(filepath.Join(dir, "one")); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, filepath.Join(dir, "one", boxFile), lineTwo+"\n")

	waitFor(t, "recreated content", func() bool { return hasTranscriptLine(rec.snapshot(), lineTwo) })
}

func TestSandboxWatchersLogAnUnreadableFolderOnce(t *testing.T) {
	file := filepath.Join(t.TempDir(), "not-a-folder")
	writeFixture(t, file, "x")

	rec := startSandboxes(t, file)

	waitFor(t, "scan error", func() bool { return logContains(rec.logLines(), "list sandboxes") })
	time.Sleep(5 * pollInterval)
	if lines := rec.logLines(); len(lines) != 1 {
		t.Errorf("log = %v, want one line", lines)
	}
}

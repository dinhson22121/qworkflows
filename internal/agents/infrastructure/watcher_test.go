package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
	"github.com/fsnotify/fsnotify"
)

func TestWatcherInitialScanIngestsMetaBeforeTranscripts(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, filepath.Join(root, testProject, testSession+".jsonl"), "main\n")
	subDir := filepath.Join(root, testProject, testSession, "subagents")
	writeFixture(t, filepath.Join(subDir, testAgent+".jsonl"), "sub\n")
	writeFixture(t, filepath.Join(subDir, testAgent+".meta.json"), `{"agentType":"Explore"}`)
	watcher, rec := newTestWatcher(t, root)

	startWatcher(t, watcher)

	waitFor(t, "three initial ingests", func() bool { return len(rec.snapshot()) == 3 })
	calls := rec.snapshot()
	if calls[0].kind != kindMeta || calls[0].source.Kind != domain.SourceSubagentMeta || calls[0].source.AgentID != testAgent {
		t.Fatalf("first call = %+v, want subagent meta ingested first", calls[0])
	}
	if string(calls[0].data) != `{"agentType":"Explore"}` {
		t.Fatalf("meta data = %q", calls[0].data)
	}
	if !hasTranscriptLine(calls[1:], "main") || !hasTranscriptLine(calls[1:], "sub") {
		t.Fatalf("transcript calls = %+v, want main and subagent lines", calls[1:])
	}
}

func TestWatcherIngestsAppendedLinesIncrementally(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, testProject, testSession+".jsonl")
	writeFixture(t, path, "one\n")
	watcher, rec := newTestWatcher(t, root)
	startWatcher(t, watcher)
	waitFor(t, "initial line", func() bool { return hasTranscriptLine(rec.snapshot(), "one") })

	appendFile(t, path, "two\n")

	waitFor(t, "appended line", func() bool { return hasTranscriptLine(rec.snapshot(), "two") })
	last := rec.snapshot()[len(rec.snapshot())-1]
	if len(last.lines) != 1 || last.lines[0] != "two" || last.reset {
		t.Fatalf("last call = %+v, want only the appended line without reset", last)
	}
}

func TestWatcherPicksUpProjectCreatedAfterStart(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, filepath.Join(root, testProject, "seed.jsonl"), "seed\n")
	watcher, rec := newTestWatcher(t, root)
	startWatcher(t, watcher)
	waitFor(t, "seed line", func() bool { return hasTranscriptLine(rec.snapshot(), "seed") })

	newProject := "-new-proj"
	writeFixture(t, filepath.Join(root, newProject, "sess.jsonl"), "hello\n")
	if err := os.MkdirAll(filepath.Join(root, testProject, "sess-2", toolResultsDir), 0o755); err != nil {
		t.Fatalf("mkdir tool-results: %v", err)
	}

	waitFor(t, "line from new project", func() bool { return hasTranscriptLine(rec.snapshot(), "hello") })
	for _, c := range rec.snapshot() {
		if c.kind == kindTranscript && c.source.ProjectDir == newProject && c.source.SessionID == "sess" {
			return
		}
	}
	t.Fatalf("no transcript call sourced from %s: %+v", newProject, rec.snapshot())
}

func TestWatcherReingestsRotatedFileFromStart(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, testProject, testSession+".jsonl")
	writeFixture(t, path, "before\n")
	watcher, rec := newTestWatcher(t, root)
	startWatcher(t, watcher)
	waitFor(t, "initial line", func() bool { return hasTranscriptLine(rec.snapshot(), "before") })

	if err := os.Rename(path, path+".1"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	writeFixture(t, path, "after\n")

	waitFor(t, "line from rotated file", func() bool { return hasTranscriptLine(rec.snapshot(), "after") })
	call, _ := findTranscriptCall(rec.snapshot(), "after")
	if !call.reset {
		t.Fatalf("rotated file ingest = %+v, want reset", call)
	}
}

func TestWatcherRereadsAFileRecreatedBeforeItsRenameEventArrives(t *testing.T) {
	path := filepath.Join(t.TempDir(), testSession+".jsonl")
	writeFixture(t, path, "after\n")
	watcher, _ := newTestWatcher(t, filepath.Dir(path))
	debounce := newDebouncer(context.Background(), time.Hour)
	defer debounce.stopAll()

	watcher.onEvent(nil, fsnotify.Event{Name: path, Op: fsnotify.Create}, debounce)
	watcher.onEvent(nil, fsnotify.Event{Name: path, Op: fsnotify.Rename}, debounce)

	if _, pending := debounce.timers[path]; !pending {
		t.Fatal("recreated file is not read again")
	}
	watcher.onEvent(nil, fsnotify.Event{Name: path + ".gone", Op: fsnotify.Remove}, debounce)
	if _, pending := debounce.timers[path+".gone"]; pending {
		t.Error("removed file is read again")
	}
}

func TestWatcherSkipsFilesOlderThanMaxAge(t *testing.T) {
	root := t.TempDir()
	base := time.Now()
	oldPath := filepath.Join(root, testProject, "a-old.jsonl")
	writeFixture(t, oldPath, "old\n")
	if err := os.Chtimes(oldPath, base.Add(-48*time.Hour), base.Add(-48*time.Hour)); err != nil {
		t.Fatalf("chtimes: %v", err)
	}
	writeFixture(t, filepath.Join(root, testProject, "b-new.jsonl"), "new\n")
	watcher, rec := newTestWatcher(t, root)
	watcher.MaxAge = time.Hour
	watcher.Now = func() time.Time { return base }

	startWatcher(t, watcher)

	waitFor(t, "recent file line", func() bool { return hasTranscriptLine(rec.snapshot(), "new") })
	if hasTranscriptLine(rec.snapshot(), "old") {
		t.Fatalf("old file was ingested: %+v", rec.snapshot())
	}
}

func TestWatcherSkipsOversizedMetaFileAndLogsIt(t *testing.T) {
	root := t.TempDir()
	metaPath := filepath.Join(root, testProject, testSession, "subagents", testAgent+".meta.json")
	writeFixture(t, metaPath, strings.Repeat("m", maxMetaBytes+100))
	watcher, rec := newTestWatcher(t, root)

	startWatcher(t, watcher)

	waitFor(t, "oversize log", func() bool { return logContains(rec.logLines(), metaPath) })
	if got := countCalls(rec.snapshot(), kindMeta); got != 0 {
		t.Fatalf("meta ingest calls = %d, want 0 for oversized file", got)
	}
}

func TestWatcherIngestsMetaFileExactlyAtLimit(t *testing.T) {
	root := t.TempDir()
	metaPath := filepath.Join(root, testProject, testSession, "subagents", testAgent+".meta.json")
	writeFixture(t, metaPath, strings.Repeat("m", maxMetaBytes))
	watcher, rec := newTestWatcher(t, root)

	startWatcher(t, watcher)

	waitFor(t, "meta ingest", func() bool { return countCalls(rec.snapshot(), kindMeta) == 1 })
	if got := len(rec.snapshot()[0].data); got != maxMetaBytes {
		t.Fatalf("meta data length = %d, want %d", got, maxMetaBytes)
	}
}

func TestWatcherLogsMetaIngestErrorWithPathOnly(t *testing.T) {
	root := t.TempDir()
	metaPath := filepath.Join(root, testProject, testSession, "subagents", testAgent+".meta.json")
	writeFixture(t, metaPath, testBadMeta)
	watcher, rec := newTestWatcher(t, root)

	startWatcher(t, watcher)

	waitFor(t, "meta error log", func() bool { return logContains(rec.logLines(), testParseError) })
	if line := rec.logLines()[0]; !strings.Contains(line, metaPath) || strings.Contains(line, testBadMeta) {
		t.Fatalf("log line = %q, want path and no file contents", line)
	}
}

func TestWatcherSkipsOldFileAtStartAndIngestsOnlyAppendedLines(t *testing.T) {
	root := t.TempDir()
	base := time.Now()
	oldPath := filepath.Join(root, testProject, "a-old.jsonl")
	writeFixture(t, oldPath, "old\n")
	setModTime(t, oldPath, base.Add(-48*time.Hour))
	writeFixture(t, filepath.Join(root, testProject, "b-new.jsonl"), "new\n")
	watcher, rec := newTestWatcher(t, root)
	watcher.MaxAge = time.Hour
	watcher.Now = func() time.Time { return base }
	startWatcher(t, watcher)
	waitFor(t, "recent file line", func() bool { return hasTranscriptLine(rec.snapshot(), "new") })

	appendFile(t, oldPath, "appended\n")

	waitFor(t, "appended line", func() bool { return hasTranscriptLine(rec.snapshot(), "appended") })
	assertNoTranscriptLine(t, rec.snapshot(), "old")
	call, _ := findTranscriptCall(rec.snapshot(), "appended")
	assertLines(t, call.lines, []string{"appended"})
}

func TestWatcherAppliesMaxAgeToDirectoryAdoptedAtRuntime(t *testing.T) {
	root := t.TempDir()
	base := time.Now()
	stage := t.TempDir()
	stagedProject := filepath.Join(stage, testProject)
	oldPath := filepath.Join(stagedProject, "a-old.jsonl")
	writeFixture(t, oldPath, "old\n")
	setModTime(t, oldPath, base.Add(-48*time.Hour))
	writeFixture(t, filepath.Join(stagedProject, "b-new.jsonl"), "fresh\n")
	watcher, rec := newTestWatcher(t, root)
	watcher.MaxAge = time.Hour
	watcher.Now = func() time.Time { return base }
	startWatcher(t, watcher)

	if err := os.Rename(stagedProject, filepath.Join(root, testProject)); err != nil {
		t.Fatalf("rename project dir: %v", err)
	}
	waitFor(t, "fresh line from adopted dir", func() bool { return hasTranscriptLine(rec.snapshot(), "fresh") })
	appendFile(t, filepath.Join(root, testProject, "a-old.jsonl"), "appended\n")

	waitFor(t, "appended line", func() bool { return hasTranscriptLine(rec.snapshot(), "appended") })
	assertNoTranscriptLine(t, rec.snapshot(), "old")
}

func TestWatcherOverflowTriggersFullRescan(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, filepath.Join(root, testProject, testSession+".jsonl"), "lost\n")
	watcher, rec := newTestWatcher(t, root)
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		t.Fatalf("NewWatcher() error = %v", err)
	}
	defer fsw.Close()

	watcher.onError(fsw, fmt.Errorf("queue: %w", fsnotify.ErrEventOverflow))

	if !hasTranscriptLine(rec.snapshot(), "lost") {
		t.Fatalf("calls = %+v, want full rescan to ingest existing file", rec.snapshot())
	}
}

func TestWatcherLogsOtherWatcherErrors(t *testing.T) {
	root := t.TempDir()
	watcher, rec := newTestWatcher(t, root)
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		t.Fatalf("NewWatcher() error = %v", err)
	}
	defer fsw.Close()

	watcher.onError(fsw, errors.New("inotify exploded"))

	if !logContains(rec.logLines(), "inotify exploded") || len(rec.snapshot()) != 0 {
		t.Fatalf("logs = %q calls = %+v, want logged error and no ingest", rec.logLines(), rec.snapshot())
	}
}

func TestWatcherRunReturnsErrorWhenRootCannotBeWatched(t *testing.T) {
	watcher, _ := newTestWatcher(t, filepath.Join(t.TempDir(), "missing"))

	err := watcher.Run(context.Background())

	if err == nil {
		t.Fatal("Run() error = nil, want error for missing root")
	}
}

func TestWatcherRunReturnsAndForgetsWhenRootIsRemoved(t *testing.T) {
	root := filepath.Join(t.TempDir(), "root")
	path := filepath.Join(root, testProject, "session-1.jsonl")
	writeFixture(t, path, lineOne+"\n")
	watcher, rec := newTestWatcher(t, root)
	done := make(chan error, 1)
	go func() { done <- watcher.Run(t.Context()) }()
	waitFor(t, "first content", func() bool { return hasTranscriptLine(rec.snapshot(), lineOne) })

	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	case <-time.After(pollDeadline):
		t.Fatal("Run() kept watching a removed root")
	}
	writeFixture(t, path, lineTwo+"\n")
	lines, reset, err := readTail(t, watcher.Tailer, path)
	if err != nil || len(lines) != 1 || !reset {
		t.Errorf("Read() = %q, %v, %v; want the new line after a reset", lines, reset, err)
	}
}

func TestWatcherRunStopsWhenContextCancelled(t *testing.T) {
	watcher, _ := newTestWatcher(t, t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- watcher.Run(ctx) }()

	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run() error = %v, want nil", err)
		}
	case <-time.After(pollDeadline):
		t.Fatal("Run() did not stop after context cancel")
	}
}

func TestListFilesSkipsToolResultsDirectories(t *testing.T) {
	root := t.TempDir()
	kept := filepath.Join(root, testProject, testSession+".jsonl")
	writeFixture(t, kept, "kept\n")
	writeFixture(t, filepath.Join(root, testProject, testSession, toolResultsDir, "result.jsonl"), "ignored\n")

	files := (&Watcher{Root: root}).listFiles(root)

	if len(files) != 1 || files[0].path != kept {
		t.Fatalf("listFiles() = %+v, want only %s", files, kept)
	}
}

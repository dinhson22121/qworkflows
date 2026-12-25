//go:build unix

package infrastructure

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
)

const pipeReturnTimeout = 5 * time.Second

func linkedFolderSetup(t *testing.T) (root, outside, link string) {
	t.Helper()
	root = t.TempDir()
	outside = t.TempDir()
	writeFixture(t, filepath.Join(outside, "session.jsonl"), lineHost+"\n")
	link = filepath.Join(root, "linked")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	return root, outside, link
}

func newWatchList(t *testing.T) *fsnotify.Watcher {
	t.Helper()
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { fsw.Close() })
	return fsw
}

func watchesPath(fsw *fsnotify.Watcher, path string) bool {
	for _, watched := range fsw.WatchList() {
		if filepath.Clean(watched) == filepath.Clean(path) {
			return true
		}
	}
	return false
}

func TestSandboxWatcherNeverWatchesALinkedFolderAtRuntime(t *testing.T) {
	root, _, link := linkedFolderSetup(t)
	w, _ := newTestWatcher(t, root)
	w.Sandbox = "box"
	fsw := newWatchList(t)
	debounce := newDebouncer(context.Background(), time.Millisecond)
	defer debounce.stopAll()

	w.onEvent(fsw, fsnotify.Event{Name: link, Op: fsnotify.Create}, debounce)

	if watchesPath(fsw, link) {
		t.Fatal("a sandbox watcher added a watch through a symbolic link")
	}
}

func TestSandboxWatcherNeverWatchesALinkedFolderInTheTree(t *testing.T) {
	root, _, link := linkedFolderSetup(t)
	w, _ := newTestWatcher(t, root)
	w.Sandbox = "box"
	fsw := newWatchList(t)

	if err := w.watchDirTree(fsw, root); err != nil {
		t.Fatal(err)
	}

	if watchesPath(fsw, link) {
		t.Fatal("the sandbox tree walk added a watch through a symbolic link")
	}
}

func TestUserWatcherStillWatchesALinkedProjectFolder(t *testing.T) {
	root, _, link := linkedFolderSetup(t)
	w, _ := newTestWatcher(t, root)
	fsw := newWatchList(t)
	debounce := newDebouncer(context.Background(), time.Millisecond)
	defer debounce.stopAll()

	w.onEvent(fsw, fsnotify.Event{Name: link, Op: fsnotify.Create}, debounce)

	if !watchesPath(fsw, link) {
		t.Fatal("a user's linked project folder is no longer watched")
	}
}

func makeNamedPipe(t *testing.T, root string) string {
	t.Helper()
	project := filepath.Join(root, "-work-app")
	if err := os.MkdirAll(project, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(project, "pipe.jsonl")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func returnsWithin(t *testing.T, what string, call func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		call()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(pipeReturnTimeout):
		t.Fatalf("%s blocked on a named pipe", what)
	}
}

func TestUserWatcherDoesNotBlockOnANamedPipe(t *testing.T) {
	root := t.TempDir()
	pipe := makeNamedPipe(t, root)
	w, rec := newTestWatcher(t, root)

	returnsWithin(t, "watcher handle", func() { w.handle(pipe) })

	if len(rec.snapshot()) != 0 {
		t.Fatalf("a named pipe was ingested: %+v", rec.snapshot())
	}
}

func TestFileTranscriptLoaderDoesNotBlockOnANamedPipe(t *testing.T) {
	pipe := makeNamedPipe(t, t.TempDir())
	loader := FileTranscriptLoader{}

	returnsWithin(t, "transcript loader", func() {
		if _, err := loader.LoadMessages("", pipe); err == nil {
			t.Error("LoadMessages() error = nil for a named pipe")
		}
	})
}

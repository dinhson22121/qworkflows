package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/agents/domain"
	"github.com/fsnotify/fsnotify"
)

const defaultDebounce = 50 * time.Millisecond

type loopEnd int

const (
	stopped loopEnd = iota
	rootRemoved
)

type TranscriptIngestor interface {
	Execute(input application.IngestInput)
}

type MetaIngestor interface {
	Execute(source domain.Source, data []byte) error
}

type SnapshotRestorer interface {
	Execute(snap domain.AgentSnapshot)
}

type Watcher struct {
	Root         string
	Sandbox      string
	Classify     func(root, path string) (domain.Source, bool)
	WatchDir     func(root, dir string) bool
	Transcripts  TranscriptIngestor
	Meta         MetaIngestor
	Restore      SnapshotRestorer
	Snapshots    *SnapshotCoordinator
	Reading      *application.ReadingProgress
	Tailer       *Tailer
	MaxAge       time.Duration
	CompactAfter time.Duration
	BatchBytes   int
	Now          func() time.Time
	Debounce     time.Duration
	Logf         func(format string, args ...any)
}

func (w *Watcher) Run(ctx context.Context) error {
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return fmt.Errorf("create fs watcher: %w", err)
	}
	defer fsw.Close()

	if err := w.watchDirTree(fsw, w.Root); err != nil {
		return err
	}
	w.ingestTree(ctx, w.Root)
	if w.Snapshots != nil && ctx.Err() == nil {
		if err := w.Snapshots.SaveNow(); err != nil {
			w.logf("save snapshot after scan: %v", err)
		}
	}

	debounce := newDebouncer(ctx, w.debounceDelay())
	defer debounce.stopAll()
	if w.loop(ctx, fsw, debounce) == rootRemoved {
		w.Tailer.ForgetAll()
	}
	return nil
}

func (w *Watcher) RunUntilDone(ctx context.Context, restartWait time.Duration) {
	for ctx.Err() == nil {
		if err := w.Run(ctx); err != nil {
			w.logf("transcript watcher stopped: %v", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(restartWait):
		}
	}
}

// RunWhenPresent waits quietly for a folder that not every machine has.
func (w *Watcher) RunWhenPresent(ctx context.Context, wait time.Duration) {
	for ctx.Err() == nil {
		if isDir(w.Root) {
			if err := w.Run(ctx); err != nil {
				w.logf("transcript watcher stopped: %v", err)
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
}

func (w *Watcher) loop(ctx context.Context, fsw *fsnotify.Watcher, debounce *debouncer) loopEnd {
	for {
		select {
		case <-ctx.Done():
			return stopped
		case event, ok := <-fsw.Events:
			if !ok {
				return stopped
			}
			if w.isRootGone(event) {
				return rootRemoved
			}
			w.onEvent(fsw, event, debounce)
		case err, ok := <-fsw.Errors:
			if !ok {
				return stopped
			}
			w.onError(fsw, err)
		case f := <-debounce.ready:
			if debounce.fired(f) {
				w.handle(f.path)
			}
		}
	}
}

// A removed root loses its watches, even when a new folder with the same inode replaces it.
func (w *Watcher) isRootGone(event fsnotify.Event) bool {
	return (event.Has(fsnotify.Remove) || event.Has(fsnotify.Rename)) && filepath.Clean(event.Name) == filepath.Clean(w.Root)
}

func (w *Watcher) onEvent(fsw *fsnotify.Watcher, event fsnotify.Event, debounce *debouncer) {
	path := filepath.Clean(event.Name)
	if event.Has(fsnotify.Remove) || event.Has(fsnotify.Rename) {
		debounce.cancel(path)
		w.Tailer.Forget(path)
		if w.Snapshots != nil {
			w.Snapshots.Forget(path)
		}
		if isRegularFile(path) {
			debounce.schedule(path)
		}
		return
	}
	if !event.Has(fsnotify.Create) && !event.Has(fsnotify.Write) {
		return
	}
	if event.Has(fsnotify.Create) && w.isDirEntry(path) {
		w.adoptDir(fsw, path)
		return
	}
	debounce.schedule(path)
}

// The create event of a rotated file can arrive before the rename of the old one.
func isRegularFile(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular()
}

func (w *Watcher) onError(fsw *fsnotify.Watcher, err error) {
	if errors.Is(err, fsnotify.ErrEventOverflow) {
		w.rescan(fsw)
		return
	}
	w.logf("fs watcher error: %v", err)
}

func (w *Watcher) rescan(fsw *fsnotify.Watcher) {
	if err := w.watchDirTree(fsw, w.Root); err != nil {
		w.logf("rescan watch: %v", err)
	}
	w.ingestTree(context.Background(), w.Root)
}

func (w *Watcher) adoptDir(fsw *fsnotify.Watcher, dir string) {
	if w.isSkipped(dir) {
		return
	}
	_ = w.watchDirTree(fsw, dir)
	w.ingestTree(context.Background(), dir)
}

func (w *Watcher) cutoff() time.Time {
	if w.MaxAge <= 0 {
		return time.Time{}
	}
	return w.now().Add(-w.MaxAge)
}

func (w *Watcher) now() time.Time {
	if w.Now == nil {
		return time.Now()
	}
	return w.Now()
}

func (w *Watcher) debounceDelay() time.Duration {
	if w.Debounce <= 0 {
		return defaultDebounce
	}
	return w.Debounce
}

func (w *Watcher) batchBytes() int {
	if w.BatchBytes <= 0 {
		return defaultBatchBytes
	}
	return w.BatchBytes
}

func (w *Watcher) logf(format string, args ...any) {
	if w.Logf != nil {
		w.Logf(format, args...)
		return
	}
	log.Printf(format, args...)
}

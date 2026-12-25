package infrastructure

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/fsnotify/fsnotify"
)

const toolResultsDir = "tool-results"

type fileEntry struct {
	path    string
	modTime time.Time
	size    int64
}

func (w *Watcher) watchDirTree(fsw *fsnotify.Watcher, dir string) error {
	if err := fsw.Add(dir); err != nil {
		return fmt.Errorf("watch %s: %w", dir, err)
	}
	return w.walk(dir, func(path string, entry fs.DirEntry) {
		if entry.IsDir() && path != dir {
			_ = fsw.Add(path)
		}
	})
}

func (w *Watcher) listFiles(dir string) []fileEntry {
	var files []fileEntry
	_ = w.walk(dir, func(path string, entry fs.DirEntry) {
		if entry.IsDir() {
			return
		}
		info, err := entry.Info()
		if err != nil {
			return
		}
		files = append(files, fileEntry{path: path, modTime: info.ModTime(), size: info.Size()})
	})
	return files
}

func splitByAge(files []fileEntry, cutoff time.Time) (recent, stale []fileEntry) {
	for _, file := range files {
		if cutoff.IsZero() || !file.modTime.Before(cutoff) {
			recent = append(recent, file)
			continue
		}
		stale = append(stale, file)
	}
	return recent, stale
}

func (w *Watcher) isSkipped(dir string) bool {
	if filepath.Base(dir) == toolResultsDir {
		return true
	}
	return w.WatchDir != nil && !w.WatchDir(w.Root, dir)
}

func (w *Watcher) walk(root string, visit func(path string, entry fs.DirEntry)) error {
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if path == root {
				return err
			}
			return nil
		}
		if entry.IsDir() && path != root && w.isSkipped(path) {
			return filepath.SkipDir
		}
		visit(path, entry)
		return nil
	})
}

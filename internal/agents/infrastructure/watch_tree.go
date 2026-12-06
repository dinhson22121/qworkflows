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
}

func watchDirTree(fsw *fsnotify.Watcher, dir string) error {
	if err := fsw.Add(dir); err != nil {
		return fmt.Errorf("watch %s: %w", dir, err)
	}
	return walkSkippingToolResults(dir, func(path string, entry fs.DirEntry) {
		if entry.IsDir() && path != dir {
			_ = fsw.Add(path)
		}
	})
}

func listFiles(dir string) []fileEntry {
	var files []fileEntry
	_ = walkSkippingToolResults(dir, func(path string, entry fs.DirEntry) {
		if entry.IsDir() {
			return
		}
		info, err := entry.Info()
		if err != nil {
			return
		}
		files = append(files, fileEntry{path: path, modTime: info.ModTime()})
	})
	return files
}

func splitByAge(files []fileEntry, cutoff time.Time) (recent, stale []string) {
	for _, file := range files {
		if cutoff.IsZero() || !file.modTime.Before(cutoff) {
			recent = append(recent, file.path)
			continue
		}
		stale = append(stale, file.path)
	}
	return recent, stale
}

func walkSkippingToolResults(root string, visit func(path string, entry fs.DirEntry)) error {
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if path == root {
				return err
			}
			return nil
		}
		if entry.IsDir() && path != root && entry.Name() == toolResultsDir {
			return filepath.SkipDir
		}
		visit(path, entry)
		return nil
	})
}

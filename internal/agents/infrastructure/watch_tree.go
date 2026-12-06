package infrastructure

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/fsnotify/fsnotify"
)

const toolResultsDir = "tool-results"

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

func listFiles(dir string, notBefore time.Time) []string {
	var files []string
	_ = walkSkippingToolResults(dir, func(path string, entry fs.DirEntry) {
		if !entry.IsDir() && isRecent(entry, notBefore) {
			files = append(files, path)
		}
	})
	return files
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

func isRecent(entry fs.DirEntry, notBefore time.Time) bool {
	if notBefore.IsZero() {
		return true
	}
	info, err := entry.Info()
	return err == nil && !info.ModTime().Before(notBefore)
}

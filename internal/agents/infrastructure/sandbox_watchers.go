package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	defaultSandboxScan = 3 * time.Second
	defaultRestartWait = 5 * time.Second
)

// SandboxWatchers runs one watcher for each direct subfolder of Dir.
type SandboxWatchers struct {
	Dir         string
	NewWatcher  func(name, root string) *Watcher
	Interval    time.Duration
	RestartWait time.Duration
	Logf        func(format string, args ...any)

	watchers map[string]*Watcher
	running  map[string]runningWatcher
	lastErr  string
}

type runningWatcher struct {
	folder fs.FileInfo
	stop   func()
}

func (s *SandboxWatchers) Run(ctx context.Context) {
	s.watchers = map[string]*Watcher{}
	s.running = map[string]runningWatcher{}
	defer s.stopAll()

	ticker := time.NewTicker(durationOr(s.Interval, defaultSandboxScan))
	defer ticker.Stop()
	for {
		s.sync(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *SandboxWatchers) sync(ctx context.Context) {
	folders, err := sandboxFolders(s.Dir)
	s.reportScan(err)
	if err != nil {
		return
	}
	for name, current := range s.running {
		if folder, ok := folders[name]; !ok || !os.SameFile(folder, current.folder) {
			current.stop()
			s.watchers[name].Tailer.ForgetAll()
			delete(s.running, name)
		}
	}
	for name, folder := range folders {
		if _, ok := s.running[name]; !ok {
			s.running[name] = runningWatcher{folder: folder, stop: s.start(ctx, name)}
		}
	}
}

func (s *SandboxWatchers) start(ctx context.Context, name string) func() {
	watcher, ok := s.watchers[name]
	if !ok {
		watcher = s.NewWatcher(name, filepath.Join(s.Dir, name))
		s.watchers[name] = watcher
	}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		watcher.RunUntilDone(ctx, durationOr(s.RestartWait, defaultRestartWait))
	}()
	return func() {
		cancel()
		<-done
	}
}

func (s *SandboxWatchers) stopAll() {
	for _, current := range s.running {
		current.stop()
	}
}

func (s *SandboxWatchers) reportScan(err error) {
	message := ""
	if err != nil {
		message = err.Error()
	}
	if message != "" && message != s.lastErr {
		s.logf("%s", message)
	}
	s.lastErr = message
}

func (s *SandboxWatchers) logf(format string, args ...any) {
	if s.Logf != nil {
		s.Logf(format, args...)
		return
	}
	log.Printf(format, args...)
}

func sandboxFolders(dir string) (map[string]fs.FileInfo, error) {
	folders := map[string]fs.FileInfo{}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return folders, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list sandboxes: %w", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if info, err := entry.Info(); err == nil {
			folders[entry.Name()] = info
		}
	}
	return folders, nil
}

func durationOr(value, fallback time.Duration) time.Duration {
	if value <= 0 {
		return fallback
	}
	return value
}

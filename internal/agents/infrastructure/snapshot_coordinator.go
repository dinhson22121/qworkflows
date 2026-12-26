package infrastructure

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"maps"
	"os"
	"sync"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

type SnapshotCoordinator struct {
	store        application.SnapshotStore
	repo         application.AgentRepository
	saveInterval time.Duration
	now          func() time.Time
	logf         func(format string, args ...any)

	mu        sync.Mutex
	loaded    map[string]application.FileSnapshot
	tracked   map[string]application.FileSnapshot
	dirty     bool
	lastSaved time.Time
}

func NewSnapshotCoordinator(
	store application.SnapshotStore,
	repo application.AgentRepository,
	saveInterval time.Duration,
	now func() time.Time,
	logf func(format string, args ...any),
) *SnapshotCoordinator {
	if saveInterval <= 0 {
		saveInterval = time.Minute
	}
	if now == nil {
		now = time.Now
	}
	if logf == nil {
		logf = log.Printf
	}
	loaded := map[string]application.FileSnapshot{}
	if store != nil {
		if snap, ok := store.Load(); ok && snap.Files != nil {
			loaded = snap.Files
		}
	}
	gone := dropMissingFiles(loaded)
	return &SnapshotCoordinator{
		dirty:        gone > 0,
		store:        store,
		repo:         repo,
		saveInterval: saveInterval,
		now:          now,
		logf:         logf,
		loaded:       loaded,
		tracked:      map[string]application.FileSnapshot{},
	}
}

func dropMissingFiles(files map[string]application.FileSnapshot) int {
	before := len(files)
	maps.DeleteFunc(files, func(path string, _ application.FileSnapshot) bool {
		_, err := os.Stat(path)
		return errors.Is(err, fs.ErrNotExist)
	})
	return before - len(files)
}

func (c *SnapshotCoordinator) Lookup(path string) (application.FileSnapshot, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	snap, ok := c.loaded[path]
	return snap, ok
}

func (c *SnapshotCoordinator) Record(path, agentID string, offset, size int64, headHash, tailHash string) {
	if c.repo == nil {
		return
	}
	agent, ok := c.repo.Get(agentID)
	if !ok {
		return
	}
	c.RecordSnapshot(path, offset, size, headHash, tailHash, agent.Snapshot())
}

func (c *SnapshotCoordinator) RecordSnapshot(path string, offset, size int64, headHash, tailHash string, agentSnap domain.AgentSnapshot) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tracked[path] = application.FileSnapshot{
		Path:     path,
		Offset:   offset,
		Size:     size,
		HeadHash: headHash,
		TailHash: tailHash,
		Agent:    agentSnap,
	}
	c.dirty = true
}

func (c *SnapshotCoordinator) Forget(path string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.tracked[path]; ok {
		delete(c.tracked, path)
		c.dirty = true
	}
}

func (c *SnapshotCoordinator) SaveNow() error {
	if c.store == nil {
		return nil
	}
	c.mu.Lock()
	if !c.dirty {
		c.mu.Unlock()
		return nil
	}
	snapshot := c.buildLocked()
	c.dirty = false
	c.lastSaved = c.now()
	c.mu.Unlock()

	if err := c.store.Save(snapshot); err != nil {
		c.mu.Lock()
		c.dirty = true
		c.mu.Unlock()
		return err
	}
	return nil
}

func (c *SnapshotCoordinator) SaveIfDue() {
	c.mu.Lock()
	due := c.dirty && c.now().Sub(c.lastSaved) >= c.saveInterval
	c.mu.Unlock()
	if !due {
		return
	}
	if err := c.SaveNow(); err != nil {
		c.logf("save snapshot: %v", err)
	}
}

func (c *SnapshotCoordinator) Run(ctx context.Context) {
	ticker := time.NewTicker(c.saveInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			if err := c.SaveNow(); err != nil {
				c.logf("save snapshot on stop: %v", err)
			}
			return
		case <-ticker.C:
			c.SaveIfDue()
		}
	}
}

func (c *SnapshotCoordinator) buildLocked() application.Snapshot {
	files := make(map[string]application.FileSnapshot, len(c.tracked))
	for path, snap := range c.tracked {
		files[path] = snap
	}
	return application.Snapshot{Files: files}
}

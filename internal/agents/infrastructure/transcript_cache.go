package infrastructure

import (
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

const (
	transcriptCacheMaxEntries = 4
	transcriptCacheTTL        = 2 * time.Minute
)

var _ application.TranscriptLoader = (*CachedTranscriptLoader)(nil)

type transcriptCacheKey struct {
	sandbox string
	path    string
}

type fileStamp struct {
	size    int64
	modTime time.Time
}

func (s fileStamp) equal(other fileStamp) bool {
	return s.size == other.size && s.modTime.Equal(other.modTime)
}

type inflightKey struct {
	key      transcriptCacheKey
	size     int64
	modified int64
}

func inflightKeyOf(key transcriptCacheKey, stamp fileStamp) inflightKey {
	return inflightKey{key: key, size: stamp.size, modified: stamp.modTime.UnixNano()}
}

type cachedTranscript struct {
	stamp     fileStamp
	messages  []domain.Message
	expiresAt time.Time
	lastUsed  time.Time
}

type inflightLoad struct {
	done     chan struct{}
	messages []domain.Message
	err      error
	panicked bool
	panicVal any
}

type CachedTranscriptLoader struct {
	Loader     application.TranscriptLoader
	Stat       func(sandbox, path string) (fileStamp, error)
	MaxEntries int
	TTL        time.Duration
	Now        func() time.Time

	mu       sync.Mutex
	entries  map[transcriptCacheKey]*cachedTranscript
	inflight map[inflightKey]*inflightLoad
	timer    *time.Timer
	closed   bool
}

func NewCachedTranscriptLoader(loader FileTranscriptLoader) *CachedTranscriptLoader {
	return &CachedTranscriptLoader{
		Loader:     loader,
		Stat:       loader.stat,
		MaxEntries: transcriptCacheMaxEntries,
		TTL:        transcriptCacheTTL,
		Now:        time.Now,
	}
}

func (c *CachedTranscriptLoader) LoadMessages(sandbox, path string) ([]domain.Message, error) {
	stamp, err := c.statFile(sandbox, path)
	if err != nil {
		return nil, err
	}
	key := transcriptCacheKey{sandbox: sandbox, path: path}
	flight := inflightKeyOf(key, stamp)

	c.mu.Lock()
	if msgs, ok := c.lookupLocked(key, stamp, c.now()); ok {
		c.mu.Unlock()
		return msgs, nil
	}
	if call, ok := c.inflight[flight]; ok {
		c.mu.Unlock()
		return waitInflight(call)
	}
	call := &inflightLoad{done: make(chan struct{})}
	if c.inflight == nil {
		c.inflight = map[inflightKey]*inflightLoad{}
	}
	c.inflight[flight] = call
	c.mu.Unlock()

	c.executeLoad(flight, stamp, call)
	if call.err != nil {
		return nil, call.err
	}
	return slices.Clone(call.messages), nil
}

func (c *CachedTranscriptLoader) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
	clear(c.entries)
	c.closed = true
}

func (c *CachedTranscriptLoader) executeLoad(flight inflightKey, stamp fileStamp, call *inflightLoad) {
	completed := false
	defer func() {
		if !completed {
			call.panicked = true
			call.panicVal = recover()
			c.finishInflight(flight, call, stamp, false)
			panic(call.panicVal)
		}
	}()
	msgs, err := c.Loader.LoadMessages(flight.key.sandbox, flight.key.path)
	call.messages = msgs
	call.err = err
	completed = true
	c.finishInflight(flight, call, stamp, err == nil)
}

func (c *CachedTranscriptLoader) finishInflight(flight inflightKey, call *inflightLoad, stamp fileStamp, cacheable bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.inflight, flight)
	if cacheable && !c.closed {
		c.storeLocked(flight.key, stamp, call.messages, c.now())
	}
	close(call.done)
}

func waitInflight(call *inflightLoad) ([]domain.Message, error) {
	<-call.done
	if call.panicked {
		return nil, fmt.Errorf("load transcript panicked: %v", call.panicVal)
	}
	if call.err != nil {
		return nil, call.err
	}
	return slices.Clone(call.messages), nil
}

func (c *CachedTranscriptLoader) lookupLocked(key transcriptCacheKey, stamp fileStamp, now time.Time) ([]domain.Message, bool) {
	entry, ok := c.entries[key]
	if !ok {
		return nil, false
	}
	if !now.Before(entry.expiresAt) || !entry.stamp.equal(stamp) {
		delete(c.entries, key)
		c.scheduleSweepLocked(now)
		return nil, false
	}
	entry.lastUsed = now
	return slices.Clone(entry.messages), true
}

func (c *CachedTranscriptLoader) storeLocked(key transcriptCacheKey, stamp fileStamp, messages []domain.Message, now time.Time) {
	c.dropExpiredLocked(now)
	if c.entries == nil {
		c.entries = map[transcriptCacheKey]*cachedTranscript{}
	}
	if _, exists := c.entries[key]; !exists && len(c.entries) >= c.maxEntries() {
		c.evictOldestLocked()
	}
	c.entries[key] = &cachedTranscript{
		stamp:     stamp,
		messages:  slices.Clone(messages),
		expiresAt: now.Add(c.ttl()),
		lastUsed:  now,
	}
	c.scheduleSweepLocked(now)
}

func (c *CachedTranscriptLoader) evictOldestLocked() {
	var oldestKey transcriptCacheKey
	var oldestTime time.Time
	first := true
	for k, e := range c.entries {
		if first || e.lastUsed.Before(oldestTime) {
			oldestKey = k
			oldestTime = e.lastUsed
			first = false
		}
	}
	if !first {
		delete(c.entries, oldestKey)
	}
}

func (c *CachedTranscriptLoader) dropExpiredLocked(now time.Time) {
	for k, e := range c.entries {
		if !now.Before(e.expiresAt) {
			delete(c.entries, k)
		}
	}
}

func (c *CachedTranscriptLoader) sweepExpired() {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	c.dropExpiredLocked(now)
	c.scheduleSweepLocked(now)
}

func (c *CachedTranscriptLoader) scheduleSweepLocked(now time.Time) {
	if c.closed {
		return
	}
	if len(c.entries) == 0 {
		if c.timer != nil {
			c.timer.Stop()
			c.timer = nil
		}
		return
	}
	var earliest time.Time
	first := true
	for _, e := range c.entries {
		if first || e.expiresAt.Before(earliest) {
			earliest = e.expiresAt
			first = false
		}
	}
	wait := max(earliest.Sub(now), 0)
	if c.timer == nil {
		c.timer = time.AfterFunc(wait, c.sweepExpired)
		return
	}
	c.timer.Reset(wait)
}

func (c *CachedTranscriptLoader) statFile(sandbox, path string) (fileStamp, error) {
	if c.Stat != nil {
		return c.Stat(sandbox, path)
	}
	return FileTranscriptLoader{}.stat(sandbox, path)
}

func (c *CachedTranscriptLoader) maxEntries() int {
	if c.MaxEntries <= 0 {
		return transcriptCacheMaxEntries
	}
	return c.MaxEntries
}

func (c *CachedTranscriptLoader) ttl() time.Duration {
	if c.TTL <= 0 {
		return transcriptCacheTTL
	}
	return c.TTL
}

func (c *CachedTranscriptLoader) now() time.Time {
	if c.Now == nil {
		return time.Now()
	}
	return c.Now()
}

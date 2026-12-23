package infrastructure

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

type spyTranscriptLoader struct {
	calls atomic.Int32
	fn    func(sandbox, path string) ([]domain.Message, error)
}

func (s *spyTranscriptLoader) LoadMessages(sandbox, path string) ([]domain.Message, error) {
	s.calls.Add(1)
	return s.fn(sandbox, path)
}

func TestCachedTranscriptLoaderHitAndInvalidateOnChange(t *testing.T) {
	path := writeTemp(t, "s1.jsonl", `{"type":"user","timestamp":"2026-04-01T10:00:00Z","message":{"role":"user","content":"v1"}}`+"\n")
	real := FileTranscriptLoader{}
	spy := &spyTranscriptLoader{fn: real.LoadMessages}
	cache := NewCachedTranscriptLoader(real)
	cache.Loader = spy
	defer cache.Close()

	msgs, err := cache.LoadMessages("", path)
	if err != nil || len(msgs) != 1 || msgs[0].Text != "v1" {
		t.Fatalf("first load = %+v, %v", msgs, err)
	}
	if _, err := cache.LoadMessages("", path); err != nil {
		t.Fatalf("second load: %v", err)
	}
	if spy.calls.Load() != 1 {
		t.Fatalf("calls after hit = %d, want 1", spy.calls.Load())
	}

	appendFile(t, path, `{"type":"user","timestamp":"2026-04-01T10:01:00Z","message":{"role":"user","content":"v2"}}`+"\n")
	msgs, err = cache.LoadMessages("", path)
	if err != nil || len(msgs) != 2 || spy.calls.Load() != 2 {
		t.Fatalf("after size change: len=%d calls=%d err=%v", len(msgs), spy.calls.Load(), err)
	}

	info, _ := os.Stat(path)
	nextTime := info.ModTime().Add(5 * time.Second)
	setModTime(t, path, nextTime)
	if _, err := cache.LoadMessages("", path); err != nil {
		t.Fatalf("after mtime change: %v", err)
	}
	if spy.calls.Load() != 3 {
		t.Fatalf("calls after mtime change = %d, want 3", spy.calls.Load())
	}
}

func TestCachedTranscriptLoaderEvictsOldestEntry(t *testing.T) {
	now := time.Date(2026, 4, 1, 10, 0, 0, 0, time.UTC)
	fixedStamp := fileStamp{size: 10, modTime: now}
	spy := &spyTranscriptLoader{fn: func(_, path string) ([]domain.Message, error) {
		return []domain.Message{{Text: path}}, nil
	}}
	cache := &CachedTranscriptLoader{
		Loader:     spy,
		Stat:       func(_, _ string) (fileStamp, error) { return fixedStamp, nil },
		MaxEntries: 2,
		TTL:        time.Minute,
		Now:        func() time.Time { return now },
	}
	defer cache.Close()

	_, _ = cache.LoadMessages("", "a")
	now = now.Add(time.Second)
	_, _ = cache.LoadMessages("", "b")
	now = now.Add(time.Second)
	_, _ = cache.LoadMessages("", "a")
	now = now.Add(time.Second)
	_, _ = cache.LoadMessages("", "c")

	if spy.calls.Load() != 3 {
		t.Fatalf("calls = %d, want 3", spy.calls.Load())
	}
	_, _ = cache.LoadMessages("", "a")
	if spy.calls.Load() != 3 {
		t.Fatalf("expected 'a' to remain cached, calls = %d", spy.calls.Load())
	}
	_, _ = cache.LoadMessages("", "b")
	if spy.calls.Load() != 4 {
		t.Fatalf("expected 'b' to be evicted, calls = %d", spy.calls.Load())
	}
}

func TestCachedTranscriptLoaderDropsExpiredEntriesWithoutReads(t *testing.T) {
	spy := &spyTranscriptLoader{fn: func(_, _ string) ([]domain.Message, error) {
		return []domain.Message{{Text: "ok"}}, nil
	}}
	cache := &CachedTranscriptLoader{
		Loader:     spy,
		Stat:       func(_, _ string) (fileStamp, error) { return fileStamp{size: 5}, nil },
		MaxEntries: 4,
		TTL:        30 * time.Millisecond,
		Now:        time.Now,
	}
	defer cache.Close()

	if _, err := cache.LoadMessages("", "a"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "expired entry dropped", func() bool {
		cache.mu.Lock()
		defer cache.mu.Unlock()
		return len(cache.entries) == 0 && cache.timer == nil
	})
	if _, err := cache.LoadMessages("", "a"); err != nil {
		t.Fatal(err)
	}
	if spy.calls.Load() != 2 {
		t.Fatalf("calls after expiry = %d, want 2", spy.calls.Load())
	}
}

func TestCachedTranscriptLoaderCoalescesParallelRequests(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	spy := &spyTranscriptLoader{fn: func(_, _ string) ([]domain.Message, error) {
		close(started)
		<-release
		return []domain.Message{{Text: "shared"}}, nil
	}}
	cache := &CachedTranscriptLoader{
		Loader:     spy,
		Stat:       func(_, _ string) (fileStamp, error) { return fileStamp{size: 1}, nil },
		MaxEntries: 4,
		TTL:        time.Minute,
	}
	defer cache.Close()

	const workers = 8
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			msgs, err := cache.LoadMessages("sb", "p")
			if err != nil || len(msgs) != 1 || msgs[0].Text != "shared" {
				errs <- errors.New("unexpected load result")
			}
		}()
	}
	<-started
	time.Sleep(10 * time.Millisecond)
	close(release)
	wg.Wait()
	close(errs)

	for err := range errs {
		t.Fatal(err)
	}
	if spy.calls.Load() != 1 {
		t.Fatalf("parallel calls = %d, want 1", spy.calls.Load())
	}
}

func TestCachedTranscriptLoaderDoesNotCacheErrors(t *testing.T) {
	fail := true
	spy := &spyTranscriptLoader{fn: func(_, _ string) ([]domain.Message, error) {
		if fail {
			return nil, errors.New("boom")
		}
		return []domain.Message{{Text: "ok"}}, nil
	}}
	cache := &CachedTranscriptLoader{
		Loader:     spy,
		Stat:       func(_, _ string) (fileStamp, error) { return fileStamp{size: 1}, nil },
		MaxEntries: 4,
		TTL:        time.Minute,
	}
	defer cache.Close()

	if _, err := cache.LoadMessages("", "a"); err == nil {
		t.Fatal("expected first call to fail")
	}
	fail = false
	msgs, err := cache.LoadMessages("", "a")
	if err != nil || len(msgs) != 1 || spy.calls.Load() != 2 {
		t.Fatalf("retry = %+v, %v, calls=%d", msgs, err, spy.calls.Load())
	}
}

func TestCachedTranscriptLoaderPanicWakesWaiters(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var shouldPanic atomic.Bool
	shouldPanic.Store(true)
	spy := &spyTranscriptLoader{fn: func(_, _ string) ([]domain.Message, error) {
		if shouldPanic.Load() {
			close(started)
			<-release
			panic("loader crash")
		}
		return []domain.Message{{Text: "recovered"}}, nil
	}}
	cache := &CachedTranscriptLoader{
		Loader:     spy,
		Stat:       func(_, _ string) (fileStamp, error) { return fileStamp{size: 1}, nil },
		MaxEntries: 4,
		TTL:        time.Minute,
	}
	defer cache.Close()

	leaderDone := make(chan any, 1)
	go func() {
		defer func() { leaderDone <- recover() }()
		_, _ = cache.LoadMessages("", "a")
	}()
	<-started

	waiterErr := make(chan error, 1)
	go func() {
		_, err := cache.LoadMessages("", "a")
		waiterErr <- err
	}()
	time.Sleep(10 * time.Millisecond)
	close(release)

	if r := <-leaderDone; r == nil {
		t.Fatal("expected leader panic")
	}
	if err := <-waiterErr; err == nil {
		t.Fatal("expected waiter to receive error after panic")
	}

	shouldPanic.Store(false)
	msgs, err := cache.LoadMessages("", "a")
	if err != nil || len(msgs) != 1 || msgs[0].Text != "recovered" {
		t.Fatalf("post-panic load = %+v, %v", msgs, err)
	}
}

func TestCachedTranscriptLoaderRespectsSandboxOpenInside(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(root, "outside.jsonl")
	if err := os.WriteFile(outside, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	sandboxes := filepath.Join(root, "sandboxes")
	if err := os.MkdirAll(filepath.Join(sandboxes, "sb1"), 0o755); err != nil {
		t.Fatal(err)
	}
	cache := NewCachedTranscriptLoader(FileTranscriptLoader{SandboxesDir: sandboxes})
	defer cache.Close()

	if _, err := cache.LoadMessages("sb1", outside); err == nil {
		t.Fatal("expected sandbox escape to fail")
	}
}

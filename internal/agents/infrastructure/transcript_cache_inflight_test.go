package infrastructure

import (
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

type gatedLoader struct {
	calls   atomic.Int32
	release chan struct{}
}

func (g *gatedLoader) LoadMessages(string, string) ([]domain.Message, error) {
	call := g.calls.Add(1)
	if call == 1 {
		<-g.release
	}
	return []domain.Message{{Text: fmt.Sprint(call)}}, nil
}

func TestCachedLoaderDoesNotShareAnInflightLoadAcrossFileStamps(t *testing.T) {
	stamp := fileStamp{size: 1, modTime: time.Unix(100, 0)}
	current := stamp
	loader := &gatedLoader{release: make(chan struct{})}
	cache := &CachedTranscriptLoader{
		Loader: loader,
		Stat:   func(string, string) (fileStamp, error) { return current, nil },
		Now:    time.Now,
	}
	t.Cleanup(cache.Close)
	firstDone := make(chan []domain.Message, 1)
	go func() {
		msgs, _ := cache.LoadMessages("", "a.jsonl")
		firstDone <- msgs
	}()
	waitForCalls(t, loader, 1)

	current = fileStamp{size: 2, modTime: time.Unix(200, 0)}
	secondDone := make(chan []domain.Message, 1)
	go func() {
		msgs, _ := cache.LoadMessages("", "a.jsonl")
		secondDone <- msgs
	}()
	select {
	case second := <-secondDone:
		if len(second) != 1 || second[0].Text != "2" {
			t.Fatalf("second load = %+v; want the newer file read", second)
		}
	case <-time.After(receiveTimeout):
		t.Fatal("second load joined the inflight load of the older file")
	}
	close(loader.release)
	<-firstDone
}

func TestCachedLoaderCloseDuringLoadKeepsTimerStopped(t *testing.T) {
	loader := &gatedLoader{release: make(chan struct{})}
	cache := &CachedTranscriptLoader{
		Loader: loader,
		Stat:   func(string, string) (fileStamp, error) { return fileStamp{size: 1}, nil },
		Now:    time.Now,
	}
	done := make(chan struct{})
	go func() {
		_, _ = cache.LoadMessages("", "a.jsonl")
		close(done)
	}()
	waitForCalls(t, loader, 1)

	cache.Close()
	close(loader.release)
	<-done

	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.timer != nil {
		t.Fatal("a load finishing after Close re-armed the sweep timer")
	}
}

func waitForCalls(t *testing.T, loader *gatedLoader, want int32) {
	t.Helper()
	deadline := time.Now().Add(receiveTimeout)
	for loader.calls.Load() < want {
		if time.Now().After(deadline) {
			t.Fatalf("loader calls = %d, want %d", loader.calls.Load(), want)
		}
		time.Sleep(time.Millisecond)
	}
}

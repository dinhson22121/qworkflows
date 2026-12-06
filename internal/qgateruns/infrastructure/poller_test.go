package infrastructure_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/qgateruns/infrastructure"
)

const (
	testPollInterval = time.Millisecond
	testWaitTimeout  = 2 * time.Second
	testTickCount    = 3
)

type countingRefresher struct {
	calls   atomic.Int32
	target  int32
	reached chan struct{}
}

func newCountingRefresher(target int32) *countingRefresher {
	return &countingRefresher{target: target, reached: make(chan struct{}, target)}
}

func (c *countingRefresher) Execute(_ context.Context) {
	if c.calls.Add(1) <= c.target {
		c.reached <- struct{}{}
	}
}

func TestPollerExecutesImmediatelyThenOnEachTick(t *testing.T) {
	refresher := newCountingRefresher(testTickCount)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		infrastructure.Poller{Refresher: refresher, Interval: testPollInterval}.Run(ctx)
	}()

	for range testTickCount {
		select {
		case <-refresher.reached:
		case <-time.After(testWaitTimeout):
			t.Fatalf("refresher ran %d times, want at least %d", refresher.calls.Load(), testTickCount)
		}
	}
	cancel()
	waitDone(t, done)
}

func TestPollerStopsWhenContextCanceled(t *testing.T) {
	refresher := newCountingRefresher(1)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		infrastructure.Poller{Refresher: refresher, Interval: testPollInterval}.Run(ctx)
	}()
	<-refresher.reached

	cancel()
	waitDone(t, done)
	callsAfterStop := refresher.calls.Load()
	time.Sleep(testPollInterval * testTickCount)

	if refresher.calls.Load() != callsAfterStop {
		t.Errorf("refresher ran after stop: %d -> %d", callsAfterStop, refresher.calls.Load())
	}
}

func TestPollerRunsOnceAndReturnsWhenContextAlreadyCanceled(t *testing.T) {
	refresher := newCountingRefresher(1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	infrastructure.Poller{Refresher: refresher, Interval: testPollInterval}.Run(ctx)

	if got := refresher.calls.Load(); got != 1 {
		t.Errorf("refresher calls = %d, want exactly the immediate run", got)
	}
}

func TestPollerUsesDefaultIntervalWhenNotSet(t *testing.T) {
	refresher := newCountingRefresher(1)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		infrastructure.Poller{Refresher: refresher}.Run(ctx)
	}()
	<-refresher.reached

	cancel()
	waitDone(t, done)
}

func waitDone(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(testWaitTimeout):
		t.Fatal("poller did not stop after context cancel")
	}
}

package infrastructure

import (
	"context"
	"testing"
	"time"
)

const testDebounceDelay = time.Millisecond

func TestDebouncerStaleFiringLeavesNewerTimerInPlace(t *testing.T) {
	d := newDebouncer(context.Background(), testDebounceDelay)
	d.schedule(testProject)
	staleID := d.timers[testProject].id
	d.schedule(testProject)
	newerID := d.timers[testProject].id

	if d.fired(firing{path: testProject, id: staleID}) {
		t.Fatal("stale firing was accepted")
	}
	if got, ok := d.timers[testProject]; !ok || got.id != newerID {
		t.Fatalf("newer timer entry = %+v, %v; want it kept", got, ok)
	}
}

func TestDebouncerNewerTimerFiresOnce(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d := newDebouncer(ctx, testDebounceDelay)
	d.schedule(testProject)
	d.schedule(testProject)

	accepted := 0
	deadline := time.After(pollDeadline)
	for accepted == 0 {
		select {
		case f := <-d.ready:
			if d.fired(f) {
				accepted++
			}
		case <-deadline:
			t.Fatal("rescheduled timer never fired")
		}
	}
	select {
	case f := <-d.ready:
		if d.fired(f) {
			t.Fatalf("timer fired twice for %s", testProject)
		}
	case <-time.After(pollInterval * 5):
	}
}

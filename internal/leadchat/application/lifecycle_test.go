package application

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type manualClock struct {
	mu  sync.Mutex
	now time.Time
}

func newManualClock() *manualClock {
	return &manualClock{now: time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)}
}

func (c *manualClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *manualClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func startThenStop(t *testing.T, h *harness) string {
	t.Helper()
	h.launcher.proc = newFakeProcess()
	info, err := StartLead{Sessions: h.sessions}.Execute(context.Background(), testUser, testProject, testModel)
	if err != nil {
		t.Fatalf("StartLead: %v", err)
	}
	if err := (StopLead{Sessions: h.sessions}).Execute(testUser, info.ID); err != nil {
		t.Fatalf("StopLead: %v", err)
	}
	return info.ID
}

func listedIDs(h *harness) map[string]bool {
	ids := map[string]bool{}
	for _, info := range (ListLeads{Sessions: h.sessions}).Execute(testUser) {
		ids[info.ID] = true
	}
	return ids
}

func TestStoppedSessionEvictedAfterTTL(t *testing.T) {
	clock := newManualClock()
	h := newHarnessWith(t, nil, clock.Now)
	id := startThenStop(t, h)

	clock.Advance(StoppedTTL)

	if listedIDs(h)[id] {
		t.Fatal("stopped session still listed after TTL")
	}
	if _, err := (SubscribeLead{Sessions: h.sessions}).Execute(testUser, id, 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("subscribe after eviction err = %v, want ErrNotFound", err)
	}
}

func TestStoppedSessionKeptBeforeTTL(t *testing.T) {
	clock := newManualClock()
	h := newHarnessWith(t, nil, clock.Now)
	id := startThenStop(t, h)

	clock.Advance(StoppedTTL - time.Second)

	if !listedIDs(h)[id] {
		t.Fatal("stopped session evicted before TTL")
	}
}

func TestRunningSessionNeverEvictedByTTL(t *testing.T) {
	clock := newManualClock()
	h := newHarnessWith(t, nil, clock.Now)
	info := h.start()

	clock.Advance(StoppedTTL * 3)

	if !listedIDs(h)[info.ID] {
		t.Fatal("running session evicted by TTL")
	}
}

func TestStoppedSessionsCappedOldestEvictedFirst(t *testing.T) {
	clock := newManualClock()
	h := newHarnessWith(t, nil, clock.Now)
	const total = MaxStoppedSessions + 5
	ids := make([]string, 0, total)
	for range total {
		ids = append(ids, startThenStop(t, h))
		clock.Advance(time.Second)
	}

	listed := listedIDs(h)

	if len(listed) != MaxStoppedSessions {
		t.Fatalf("kept %d stopped sessions, want %d", len(listed), MaxStoppedSessions)
	}
	for _, id := range ids[:total-MaxStoppedSessions] {
		if listed[id] {
			t.Fatalf("oldest stopped session %s was not evicted", id)
		}
	}
	for _, id := range ids[total-MaxStoppedSessions:] {
		if !listed[id] {
			t.Fatalf("recent stopped session %s was evicted", id)
		}
	}
}

func TestEvictionKeepsActiveSessionsCountable(t *testing.T) {
	clock := newManualClock()
	h := newHarnessWith(t, nil, clock.Now)
	for range MaxStoppedSessions + 1 {
		startThenStop(t, h)
		clock.Advance(time.Second)
	}
	h.launcher.proc = newFakeProcess()
	if _, err := (StartLead{Sessions: h.sessions}).Execute(context.Background(), testUser, testProject, testModel); err != nil {
		t.Fatalf("start after many stopped sessions: %v", err)
	}

	if got := len((ListLeads{Sessions: h.sessions}).Execute(testUser)); got != MaxStoppedSessions+1 {
		t.Fatalf("listed %d, want %d stopped plus one active", got, MaxStoppedSessions+1)
	}
}

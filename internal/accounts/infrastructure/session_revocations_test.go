package infrastructure

import (
	"sync"
	"testing"
	"time"
)

type manualClock struct {
	mu  sync.Mutex
	now time.Time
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

func newRevocationsWithClock(start time.Time) (*MemorySessionRevocations, *manualClock) {
	clock := &manualClock{now: start}
	return NewMemorySessionRevocations(clock.Now), clock
}

func TestRevokedSessionIsReportedUntilItExpires(t *testing.T) {
	revocations, clock := newRevocationsWithClock(codecNow)
	revocations.Revoke("session-1", codecNow.Add(time.Hour))

	if !revocations.IsRevoked("session-1") {
		t.Fatal("revoked session must be reported as revoked")
	}
	if revocations.IsRevoked("session-2") {
		t.Fatal("unrelated session must not be reported as revoked")
	}
	clock.Advance(time.Hour)
	if revocations.IsRevoked("session-1") {
		t.Fatal("entry must be dropped once the session expires")
	}
}

func TestRevokeIgnoresAlreadyExpiredSession(t *testing.T) {
	revocations, _ := newRevocationsWithClock(codecNow)

	revocations.Revoke("session-1", codecNow.Add(-time.Second))

	if len(revocations.entries) != 0 {
		t.Fatalf("entries = %d, want 0 for an expired session", len(revocations.entries))
	}
}

func TestRevocationsPruneExpiredEntriesLazily(t *testing.T) {
	revocations, clock := newRevocationsWithClock(codecNow)
	revocations.Revoke("short-lived", codecNow.Add(time.Minute))
	revocations.Revoke("long-lived", codecNow.Add(time.Hour))

	clock.Advance(2 * time.Minute)
	revocations.Revoke("third", codecNow.Add(2*time.Hour))

	if _, ok := revocations.entries["short-lived"]; ok {
		t.Fatal("expired entry must be pruned on the next write")
	}
	if len(revocations.entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(revocations.entries))
	}
}

func TestRevocationsAreSafeForConcurrentUse(t *testing.T) {
	revocations, _ := newRevocationsWithClock(codecNow)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			revocations.Revoke("session-1", codecNow.Add(time.Hour))
			_ = revocations.IsRevoked("session-1")
		}()
	}
	wg.Wait()

	if !revocations.IsRevoked("session-1") {
		t.Fatal("session must remain revoked after concurrent writes")
	}
}

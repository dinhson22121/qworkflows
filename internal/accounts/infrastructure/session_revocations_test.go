package infrastructure

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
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

func revocationsPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "revocations.jsonl")
}

func openStore(t *testing.T, path string, clock *manualClock) *FileSessionRevocations {
	t.Helper()
	store, err := NewFileSessionRevocations(path, clock.Now)
	if err != nil {
		t.Fatalf("NewFileSessionRevocations() error = %v", err)
	}
	return store
}

func mustRevoke(t *testing.T, store *FileSessionRevocations, sessionID string, expiresAt time.Time) {
	t.Helper()
	if err := store.Revoke(sessionID, expiresAt); err != nil {
		t.Fatalf("Revoke(%s) error = %v", sessionID, err)
	}
}

func mustIsRevoked(t *testing.T, store *FileSessionRevocations, sessionID string) bool {
	t.Helper()
	revoked, err := store.IsRevoked(sessionID)
	if err != nil {
		t.Fatalf("IsRevoked(%s) error = %v", sessionID, err)
	}
	return revoked
}

func readRevocationRecords(t *testing.T, path string) []revocationRecord {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open revocations file: %v", err)
	}
	defer file.Close()
	var records []revocationRecord
	decoder := json.NewDecoder(file)
	for {
		var record revocationRecord
		err := decoder.Decode(&record)
		if err == io.EOF {
			return records
		}
		if err != nil {
			t.Fatalf("decode revocation record: %v", err)
		}
		records = append(records, record)
	}
}

func TestRevocationPersistsAcrossReopen(t *testing.T) {
	path := revocationsPath(t)
	clock := &manualClock{now: codecNow}
	store := openStore(t, path, clock)
	mustRevoke(t, store, "session-1", codecNow.Add(time.Hour))

	reopened := openStore(t, path, clock)

	if !mustIsRevoked(t, reopened, "session-1") {
		t.Fatal("revocation must survive reopening the store")
	}
	if mustIsRevoked(t, reopened, "session-2") {
		t.Fatal("unrelated session must not be reported as revoked")
	}
}

func TestRevokedSessionIsReportedUntilItExpires(t *testing.T) {
	clock := &manualClock{now: codecNow}
	store := openStore(t, revocationsPath(t), clock)
	mustRevoke(t, store, "session-1", codecNow.Add(time.Hour))

	if !mustIsRevoked(t, store, "session-1") {
		t.Fatal("revoked session must be reported as revoked")
	}
	clock.Advance(time.Hour)
	if mustIsRevoked(t, store, "session-1") {
		t.Fatal("entry must stop matching once the session expires")
	}
}

func TestRevokeIgnoresAlreadyExpiredSession(t *testing.T) {
	path := revocationsPath(t)
	clock := &manualClock{now: codecNow}
	store := openStore(t, path, clock)

	mustRevoke(t, store, "session-1", codecNow.Add(-time.Second))

	if records := readRevocationRecords(t, path); len(records) != 0 {
		t.Fatalf("records = %d, want 0 for an expired session", len(records))
	}
}

func TestRevokeAppendsOnlyOncePerSession(t *testing.T) {
	path := revocationsPath(t)
	store := openStore(t, path, &manualClock{now: codecNow})

	mustRevoke(t, store, "session-1", codecNow.Add(time.Hour))
	mustRevoke(t, store, "session-1", codecNow.Add(time.Hour))

	if records := readRevocationRecords(t, path); len(records) != 1 {
		t.Fatalf("records = %d, want 1", len(records))
	}
}

func TestReopenSkipsExpiredAndCorruptRecordsAndCompactsFile(t *testing.T) {
	path := revocationsPath(t)
	live, _ := json.Marshal(revocationRecord{ID: "live", ExpiresAt: codecNow.Add(time.Hour)})
	expired, _ := json.Marshal(revocationRecord{ID: "expired", ExpiresAt: codecNow.Add(-time.Minute)})
	content := "{not json\n" + string(expired) + "\n\n" + string(live) + "\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("seed revocations file: %v", err)
	}

	store := openStore(t, path, &manualClock{now: codecNow})

	records := readRevocationRecords(t, path)
	if len(records) != 1 || records[0].ID != "live" {
		t.Fatalf("compacted records = %+v, want only the live record", records)
	}
	if !mustIsRevoked(t, store, "live") {
		t.Fatal("live record must be loaded")
	}
	if mustIsRevoked(t, store, "expired") {
		t.Fatal("expired record must not be loaded")
	}
}

func TestCompactedFileHasOwnerOnlyPermissionsAndNoTempLeftovers(t *testing.T) {
	path := revocationsPath(t)

	openStore(t, path, &manualClock{now: codecNow})

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat revocations file: %v", err)
	}
	if perm := info.Mode().Perm(); perm != revocationsFileMode {
		t.Fatalf("file mode = %o, want %o", perm, revocationsFileMode)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("dir entries = %d, want only the revocations file", len(entries))
	}
}

func TestRevokeReportsWriteFailureWithoutRevoking(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	path := filepath.Join(dir, "revocations.jsonl")
	store := openStore(t, path, &manualClock{now: codecNow})
	if err := os.RemoveAll(dir); err != nil {
		t.Fatalf("remove data dir: %v", err)
	}

	err := store.Revoke("session-1", codecNow.Add(time.Hour))

	if err == nil {
		t.Fatal("Revoke() error = nil, want write failure")
	}
	if mustIsRevoked(t, store, "session-1") {
		t.Fatal("failed revocation must not be reported as effective")
	}
}

func TestNewFileSessionRevocationsFailsWhenPathIsDirectory(t *testing.T) {
	if _, err := NewFileSessionRevocations(t.TempDir(), (&manualClock{now: codecNow}).Now); err == nil {
		t.Fatal("NewFileSessionRevocations() error = nil, want failure for a directory path")
	}
}

func TestPruneDropsExpiredEntriesOnNextWriteAfterInterval(t *testing.T) {
	clock := &manualClock{now: codecNow}
	store := openStore(t, revocationsPath(t), clock)
	mustRevoke(t, store, "short-lived", codecNow.Add(time.Minute))
	mustRevoke(t, store, "long-lived", codecNow.Add(time.Hour))

	clock.Advance(2 * time.Minute)
	mustRevoke(t, store, "third", codecNow.Add(2*time.Hour))

	if _, ok := store.entries["short-lived"]; ok {
		t.Fatal("expired entry must be pruned once the prune interval has elapsed")
	}
	if len(store.entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(store.entries))
	}
}

func TestPruneDoesNotRunWithinInterval(t *testing.T) {
	clock := &manualClock{now: codecNow}
	store := openStore(t, revocationsPath(t), clock)
	mustRevoke(t, store, "first", codecNow.Add(time.Hour))
	clock.Advance(30 * time.Second)
	mustRevoke(t, store, "short-lived", clock.Now().Add(10*time.Second))
	clock.Advance(20 * time.Second)

	mustRevoke(t, store, "second", codecNow.Add(2*time.Hour))

	if _, ok := store.entries["short-lived"]; !ok {
		t.Fatal("entry must not be pruned before the interval elapses")
	}
	if mustIsRevoked(t, store, "short-lived") {
		t.Fatal("expired entry must not match even before it is pruned")
	}
}

func TestRevocationsAreSafeForConcurrentUse(t *testing.T) {
	store := openStore(t, revocationsPath(t), &manualClock{now: codecNow})
	var wg sync.WaitGroup
	for i := range 16 {
		sessionID := fmt.Sprintf("session-%d", i)
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = store.Revoke(sessionID, codecNow.Add(time.Hour))
			_, _ = store.IsRevoked(sessionID)
		}()
	}
	wg.Wait()

	for i := range 16 {
		if !mustIsRevoked(t, store, fmt.Sprintf("session-%d", i)) {
			t.Fatalf("session-%d must remain revoked after concurrent writes", i)
		}
	}
}

package infrastructure

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

var fixedAt = time.Date(2026, 12, 6, 9, 30, 0, 0, time.UTC)

func newTestAuditLog(t *testing.T) (*FileAuditLog, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "audit", "lead.jsonl")
	log, err := NewFileAuditLog(path)
	if err != nil {
		t.Fatalf("NewFileAuditLog: %v", err)
	}
	return log, path
}

func entryAt(n int) domain.AuditEntry {
	return domain.AuditEntry{
		At:        fixedAt.Add(time.Duration(n) * time.Minute),
		User:      "alice",
		SessionID: "sess-1",
		Project:   "demo",
		RequestID: fmt.Sprintf("req-%d", n),
		Tool:      "Write",
		Summary:   "write note",
		Outcome:   domain.AuditAllow,
		By:        "alice",
		Result:    "ok",
	}
}

func TestNewFileAuditLogCreatesPrivateDirAndFile(t *testing.T) {
	_, path := newTestAuditLog(t)

	dirInfo, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatalf("stat dir: %v", err)
	}
	fileInfo, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat file: %v", err)
	}
	if got := dirInfo.Mode().Perm(); got != 0o700 {
		t.Errorf("dir perm = %o, want 700", got)
	}
	if got := fileInfo.Mode().Perm(); got != 0o600 {
		t.Errorf("file perm = %o, want 600", got)
	}
}

func TestNewFileAuditLogTightensExistingFilePermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lead.jsonl")
	if err := os.WriteFile(path, []byte{}, 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}

	if _, err := NewFileAuditLog(path); err != nil {
		t.Fatalf("NewFileAuditLog: %v", err)
	}

	info, _ := os.Stat(path)
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("perm = %o, want 600", got)
	}
}

func TestNewFileAuditLogFailsWhenParentIsAFile(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatalf("seed: %v", err)
	}

	if _, err := NewFileAuditLog(filepath.Join(blocker, "lead.jsonl")); err == nil {
		t.Fatal("expected error when parent is a file")
	}
}

func TestAppendWritesOneJSONObjectPerLine(t *testing.T) {
	log, path := newTestAuditLog(t)

	if err := log.Append(entryAt(1)); err != nil {
		t.Fatalf("Append: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) != 1 {
		t.Fatalf("lines = %d, want 1", len(lines))
	}
	var rec map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &rec); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	wantFields := map[string]any{
		"at": "2026-12-06T09:31:00Z", "user": "alice", "sessionId": "sess-1", "project": "demo",
		"requestId": "req-1", "tool": "Write", "summary": "write note", "outcome": "allow",
		"by": "alice", "result": "ok",
	}
	for key, want := range wantFields {
		if rec[key] != want {
			t.Errorf("field %s = %v, want %v", key, rec[key], want)
		}
	}
}

func TestRecentReturnsNewestFirstWithinLimit(t *testing.T) {
	log, _ := newTestAuditLog(t)
	for n := 1; n <= 5; n++ {
		if err := log.Append(entryAt(n)); err != nil {
			t.Fatalf("Append %d: %v", n, err)
		}
	}

	got, err := log.Recent(3)

	if err != nil {
		t.Fatalf("Recent: %v", err)
	}
	wantIDs := []string{"req-5", "req-4", "req-3"}
	if len(got) != len(wantIDs) {
		t.Fatalf("len = %d, want %d", len(got), len(wantIDs))
	}
	for i, want := range wantIDs {
		if got[i].RequestID != want {
			t.Errorf("entry %d = %s, want %s", i, got[i].RequestID, want)
		}
	}
	if !got[0].At.Equal(entryAt(5).At) || got[0].Outcome != domain.AuditAllow {
		t.Fatalf("decoded entry mismatch: %+v", got[0])
	}
}

func TestRecentOnMissingFileIsEmpty(t *testing.T) {
	log := &FileAuditLog{path: filepath.Join(t.TempDir(), "missing.jsonl")}

	got, err := log.Recent(10)

	if err != nil || len(got) != 0 {
		t.Fatalf("got %v err=%v", got, err)
	}
}

func TestRecentNonPositiveLimitReturnsEmpty(t *testing.T) {
	log, _ := newTestAuditLog(t)
	_ = log.Append(entryAt(1))

	for _, limit := range []int{0, -1} {
		got, err := log.Recent(limit)
		if err != nil || len(got) != 0 {
			t.Fatalf("limit %d: got %v err=%v", limit, got, err)
		}
	}
}

func TestRecentSkipsCorruptLines(t *testing.T) {
	log, path := newTestAuditLog(t)
	_ = log.Append(entryAt(1))
	appendRaw(t, path, "{not json\n\n{\"at\":\"yesterday\"}\n")
	_ = log.Append(entryAt(2))

	got, err := log.Recent(10)

	if err != nil {
		t.Fatalf("Recent: %v", err)
	}
	if len(got) != 2 || got[0].RequestID != "req-2" || got[1].RequestID != "req-1" {
		t.Fatalf("got %+v", got)
	}
}

func TestRecentReadsOnlyTailWindowAndDropsPartialFirstLine(t *testing.T) {
	log, path := newTestAuditLog(t)
	filler := strings.Repeat("z", 600)
	bulk := strings.Repeat(`{"at":"2026-01-01T00:00:00Z","summary":"`+filler+`"}`+"\n", 3000)
	appendRaw(t, path, bulk)
	_ = log.Append(entryAt(7))

	got, err := log.Recent(1)

	if err != nil {
		t.Fatalf("Recent: %v", err)
	}
	if len(got) != 1 || got[0].RequestID != "req-7" {
		t.Fatalf("got %+v", got)
	}
}

func TestRecentWindowOffsetWithoutNewlineReturnsNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "one-line.jsonl")
	appendRaw(t, path, strings.Repeat("q", auditReadWindow+100))
	log := &FileAuditLog{path: path}

	got, err := log.Recent(5)

	if err != nil || len(got) != 0 {
		t.Fatalf("got %d entries err=%v", len(got), err)
	}
}

func TestRecentReturnsErrorWhenPathIsDirectory(t *testing.T) {
	dir := t.TempDir()
	log := &FileAuditLog{path: dir}

	if _, err := log.Recent(1); err == nil {
		t.Fatal("expected error reading a directory")
	}
}

func TestAppendFailsWhenPathIsDirectory(t *testing.T) {
	dir := t.TempDir()
	log := &FileAuditLog{path: dir}

	if err := log.Append(entryAt(1)); err == nil {
		t.Fatal("expected error appending to a directory")
	}
}

func TestConcurrentAppendsKeepLinesIntact(t *testing.T) {
	log, path := newTestAuditLog(t)
	const writers = 8
	const perWriter = 25
	var wg sync.WaitGroup
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < perWriter; i++ {
				if err := log.Append(entryAt(w*perWriter + i)); err != nil {
					t.Errorf("Append: %v", err)
				}
			}
		}(w)
	}
	wg.Wait()

	got, err := log.Recent(writers * perWriter * 2)

	if err != nil {
		t.Fatalf("Recent: %v", err)
	}
	if len(got) != writers*perWriter {
		raw, _ := os.ReadFile(path)
		t.Fatalf("decoded %d entries, want %d (file bytes %d)", len(got), writers*perWriter, len(raw))
	}
}

func TestRecentLimitedByDefaultWindowAfterManyEntries(t *testing.T) {
	log, _ := newTestAuditLog(t)
	for n := 0; n < 3; n++ {
		_ = log.Append(entryAt(n))
	}

	got, err := log.Recent(50)

	if err != nil || len(got) != 3 {
		t.Fatalf("got %d err=%v", len(got), err)
	}
}

func appendRaw(t *testing.T, path, content string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if _, err := f.WriteString(content); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
}

func TestRecentForReadsPastOtherUsersEntriesUntilLimitOrFileEnd(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	log, err := NewFileAuditLog(path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for i := 0; i < 3; i++ {
		if err := log.Append(domain.AuditEntry{At: now, User: "Alice@Example.com", RequestID: "mine"}); err != nil {
			t.Fatal(err)
		}
	}
	theirs, err := json.Marshal(toRecord(domain.AuditEntry{At: now, User: "bob@example.com", RequestID: "theirs"}))
	if err != nil {
		t.Fatal(err)
	}
	appendRaw(t, path, strings.Repeat(string(theirs)+"\n", 3000))

	got, partial, err := log.RecentFor("alice@example.com", 10)

	if err != nil || len(got) != 3 || partial {
		t.Fatalf("RecentFor = %d entries, err %v; want 3", len(got), err)
	}
	if limited, _, _ := log.RecentFor("bob@example.com", 2); len(limited) != 2 {
		t.Fatalf("limit not honoured: %d", len(limited))
	}
	if none, _, _ := log.RecentFor("alice@example.com", 0); len(none) != 0 {
		t.Fatal("limit 0 must return nothing")
	}
}

func TestRecentForFlagsWindowCutBeforeLimit(t *testing.T) {
	const tinyWindow = 1000
	tests := []struct {
		name        string
		window      int64
		limit       int
		wantPartial bool
	}{
		{"whole file scanned", auditScanWindow, 50, false},
		{"window hit but limit reached", tinyWindow, 1, false},
		{"window hit before limit", tinyWindow, 50, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			log, _ := newTestAuditLog(t)
			for n := 0; n < 20; n++ {
				if err := log.Append(entryAt(n)); err != nil {
					t.Fatalf("Append: %v", err)
				}
			}
			log.scanWindow = tt.window

			_, partial, err := log.RecentFor("alice", tt.limit)

			if err != nil || partial != tt.wantPartial {
				t.Fatalf("partial = %v err=%v, want %v", partial, err, tt.wantPartial)
			}
		})
	}
}

func TestRecentForDoesNotHoldAppendLockDuringScan(t *testing.T) {
	log, _ := newTestAuditLog(t)
	if err := log.Append(entryAt(1)); err != nil {
		t.Fatalf("seed Append: %v", err)
	}
	appended := make(chan error, 1)
	log.afterSnapshot = func() {
		go func() { appended <- log.Append(entryAt(2)) }()
		select {
		case err := <-appended:
			if err != nil {
				t.Errorf("Append during scan: %v", err)
			}
		case <-time.After(eventTimeout):
			t.Error("Append blocked while RecentFor was scanning")
		}
	}

	if _, _, err := log.RecentFor("alice", 10); err != nil {
		t.Fatalf("RecentFor: %v", err)
	}
}

func TestRecentForIgnoresEntriesAppendedAfterSnapshot(t *testing.T) {
	log, _ := newTestAuditLog(t)
	if err := log.Append(entryAt(1)); err != nil {
		t.Fatalf("seed Append: %v", err)
	}
	log.afterSnapshot = func() {
		if err := log.Append(entryAt(2)); err != nil {
			t.Errorf("Append after snapshot: %v", err)
		}
	}

	got, _, err := log.RecentFor("alice", 10)

	if err != nil || len(got) != 1 || got[0].RequestID != "req-1" {
		t.Fatalf("got %+v err=%v, want only req-1", got, err)
	}
}

func TestAppendRepairsTornTailBeforeWritingNewEntry(t *testing.T) {
	log, path := newTestAuditLog(t)
	if err := log.Append(entryAt(1)); err != nil {
		t.Fatalf("Append first: %v", err)
	}
	appendRaw(t, path, `{"at":"2026-12-06T09:31:00Z","user":"alice","summ`)
	if err := log.Append(entryAt(2)); err != nil {
		t.Fatalf("Append after torn tail: %v", err)
	}

	got, err := log.Recent(10)

	if err != nil || len(got) != 2 || got[0].RequestID != "req-2" || got[1].RequestID != "req-1" {
		t.Fatalf("got %+v err=%v, want req-2 then req-1", got, err)
	}
}

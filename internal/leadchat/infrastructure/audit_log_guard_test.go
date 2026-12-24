package infrastructure

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

func symlinkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation needs privileges on windows")
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}
}

func TestNewFileAuditLogRefusesSymlinkWithoutTouchingTarget(t *testing.T) {
	target := filepath.Join(t.TempDir(), "victim.txt")
	if err := os.WriteFile(target, []byte("keep"), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	path := filepath.Join(t.TempDir(), "lead.jsonl")
	symlinkOrSkip(t, target, path)

	if _, err := NewFileAuditLog(path); err == nil {
		t.Fatal("NewFileAuditLog accepted a symlink")
	}

	info, _ := os.Stat(target)
	data, _ := os.ReadFile(target)
	if string(data) != "keep" || info.Mode().Perm() != 0o644 {
		t.Fatalf("target changed: data=%q perm=%o", data, info.Mode().Perm())
	}
}

func TestAppendRefusesSymlinkSwappedIntoPlaceWithoutWritingTarget(t *testing.T) {
	log, path := newTestAuditLog(t)
	target := filepath.Join(t.TempDir(), "victim.txt")
	if err := os.WriteFile(target, []byte("keep"), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatalf("remove: %v", err)
	}
	symlinkOrSkip(t, target, path)

	if err := log.Append(entryAt(1)); err == nil {
		t.Fatal("Append followed a symlink")
	}

	data, _ := os.ReadFile(target)
	if string(data) != "keep" {
		t.Fatalf("target written: %q", data)
	}
}

func TestAppendRotatesWhenLimitIsReachedAndKeepsOneOldFile(t *testing.T) {
	log, path := newTestAuditLog(t)
	log.maxBytes = 400

	for n := 1; n <= 12; n++ {
		if err := log.Append(entryAt(n)); err != nil {
			t.Fatalf("Append %d: %v", n, err)
		}
	}

	rotated := path + ".1"
	if _, err := os.Stat(rotated); err != nil {
		t.Fatalf("rotated file missing: %v", err)
	}
	if _, err := os.Stat(path + ".2"); !os.IsNotExist(err) {
		t.Fatalf("more than one old file kept: %v", err)
	}
	info, _ := os.Stat(path)
	if info.Size() > 400 {
		t.Fatalf("current file size %d exceeds limit", info.Size())
	}
	for _, p := range []string{path, rotated} {
		if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
			t.Fatalf("%s perm = %o, want 600", p, fi.Mode().Perm())
		}
	}
}

func TestRecentShowsEntriesAcrossRotation(t *testing.T) {
	log, _ := newTestAuditLog(t)
	log.maxBytes = 400
	for n := 1; n <= 12; n++ {
		if err := log.Append(entryAt(n)); err != nil {
			t.Fatalf("Append %d: %v", n, err)
		}
	}

	got, err := log.Recent(12)

	if err != nil {
		t.Fatalf("Recent: %v", err)
	}
	assertNewestFirst(t, got, 12)
	if len(got) < 3 {
		t.Fatalf("Recent after rotation kept %d entries, want the current and rotated file", len(got))
	}
}

func TestRecentForShowsRightAfterRotation(t *testing.T) {
	log, _ := newTestAuditLog(t)
	log.maxBytes = 400
	for n := 1; n <= 7; n++ {
		if err := log.Append(entryAt(n)); err != nil {
			t.Fatalf("Append %d: %v", n, err)
		}
	}

	got, _, err := log.RecentFor("alice", 7)

	if err != nil {
		t.Fatalf("RecentFor: %v", err)
	}
	assertNewestFirst(t, got, 7)
}

func assertNewestFirst(t *testing.T, got []domain.AuditEntry, newest int) {
	t.Helper()
	for i, entry := range got {
		if want := fmt.Sprintf("req-%d", newest-i); entry.RequestID != want {
			t.Fatalf("entry %d = %q, want %q", i, entry.RequestID, want)
		}
	}
}

func scanNewest(path string, size, window, chunk int64, limit int, keep func(domain.AuditEntry) bool) ([]domain.AuditEntry, bool, error) {
	if size == 0 {
		return []domain.AuditEntry{}, false, nil
	}
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return []domain.AuditEntry{}, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = f.Close() }()
	return scanNewestFrom(f, size, window, chunk, limit, keep)
}

func fileSize(path string) (int64, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

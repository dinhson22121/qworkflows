package infrastructure

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var errWriteStep = errors.New("write step failed")

func TestReplaceFileFailsWhenTempFileCannotBeCreated(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "revocations.jsonl")

	err := replaceFile(path, func(*os.File) error { return nil })

	if err == nil {
		t.Fatal("replaceFile() error = nil, want temp file failure")
	}
}

func TestReplaceFileKeepsOriginalWhenWriteFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "revocations.jsonl")
	if err := os.WriteFile(path, []byte("original\n"), revocationsFileMode); err != nil {
		t.Fatalf("seed file: %v", err)
	}

	err := replaceFile(path, func(*os.File) error { return errWriteStep })

	if !errors.Is(err, errWriteStep) {
		t.Fatalf("replaceFile() error = %v, want errWriteStep", err)
	}
	raw, _ := os.ReadFile(path)
	if string(raw) != "original\n" {
		t.Fatalf("file content = %q, want original content kept", raw)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Fatalf("dir entries = %d, want temp file removed", len(entries))
	}
}

func TestWriteAndSyncPropagatesWriteFailure(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "probe-*")
	if err != nil {
		t.Fatalf("create temp: %v", err)
	}

	err = writeAndSync(file, func(*os.File) error { return errWriteStep })

	if !errors.Is(err, errWriteStep) {
		t.Fatalf("writeAndSync() error = %v, want errWriteStep", err)
	}
}

func TestWriteRevocationLinesFailsOnClosedFile(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "probe-*")
	if err != nil {
		t.Fatalf("create temp: %v", err)
	}
	_ = file.Close()

	err = writeRevocationLines(file, map[string]time.Time{"session-1": codecNow.Add(time.Hour)})

	if err == nil {
		t.Fatal("writeRevocationLines() error = nil, want failure on closed file")
	}
}

func TestSyncDirFailsWhenDirectoryIsMissing(t *testing.T) {
	if err := syncDir(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("syncDir() error = nil, want missing directory failure")
	}
}

func TestAppendRevocationFailsWhenDirectoryIsMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "revocations.jsonl")

	err := appendRevocation(path, revocationRecord{ID: "session-1", ExpiresAt: codecNow.Add(time.Hour)})

	if err == nil {
		t.Fatal("appendRevocation() error = nil, want open failure")
	}
}

func TestRevokeAfterTornTailKeepsBothRecordsOnReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "revocations.jsonl")
	now := time.Now()
	expiry := now.Add(time.Hour).UTC().Format(time.RFC3339)
	torn := `{"id":"first","expires_at":"` + expiry + `"}` + "\n" + `{"id":"torn","expires_at":"`
	if err := os.WriteFile(path, []byte(torn), revocationsFileMode); err != nil {
		t.Fatalf("seed file: %v", err)
	}
	clock := func() time.Time { return now }
	store, err := NewFileSessionRevocations(path, clock)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if err := os.WriteFile(path, []byte(torn), revocationsFileMode); err != nil {
		t.Fatalf("re-tear file: %v", err)
	}

	if err := store.Revoke("good", now.Add(time.Hour)); err != nil {
		t.Fatalf("Revoke() error = %v", err)
	}
	if err := store.Revoke("later", now.Add(time.Hour)); err != nil {
		t.Fatalf("Revoke() error = %v", err)
	}

	reloaded, err := NewFileSessionRevocations(path, clock)
	if err != nil {
		t.Fatalf("reload store: %v", err)
	}
	for _, id := range []string{"first", "good", "later"} {
		if revoked, _ := reloaded.IsRevoked(id); !revoked {
			t.Errorf("IsRevoked(%q) = false after reload", id)
		}
	}
	if raw, _ := os.ReadFile(path); strings.Count(string(raw), "\n") < 3 {
		t.Errorf("file content = %q, want records on separate lines", raw)
	}
}

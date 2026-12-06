package infrastructure

import (
	"errors"
	"os"
	"path/filepath"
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

package infrastructure

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFileTranscriptLoaderReadsMessagesFromDisk(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session.jsonl")
	content := `{"type":"user","timestamp":"2026-04-01T10:00:00Z","message":{"role":"user","content":"hello"}}` + "\n" +
		`{"type":"assistant","timestamp":"2026-04-01T10:00:05Z","message":{"id":"m1","role":"assistant","model":"claude-opus-4-6","content":[{"type":"text","text":"hi there"}]}}` + "\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write transcript: %v", err)
	}

	msgs, err := FileTranscriptLoader{}.LoadMessages("", path)
	if err != nil {
		t.Fatalf("LoadMessages: %v", err)
	}
	if len(msgs) != 2 || msgs[0].Text != "hello" || msgs[1].Text != "hi there" {
		t.Fatalf("messages = %+v", msgs)
	}
}

func TestFileTranscriptLoaderReturnsErrorForMissingFile(t *testing.T) {
	loader := FileTranscriptLoader{}
	if _, err := loader.LoadMessages("", filepath.Join(t.TempDir(), "missing.jsonl")); err == nil {
		t.Fatal("expected error for missing file")
	}
}

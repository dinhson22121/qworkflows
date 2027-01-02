package sessions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSession(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, claudeSessionsDir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, claudeSessionsDir, name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestClaudeSessionsReadsOnlyValidJSONFiles(t *testing.T) {
	dir := t.TempDir()
	writeSession(t, dir, "10.json", `{"pid": 10, "sessionId": "s-10"}`)
	writeSession(t, dir, "broken.json", `{"pid": `)
	writeSession(t, dir, "notes.txt", `{"pid": 11, "sessionId": "s-txt"}`)
	writeSession(t, dir, "big.json", `{"pid": 12, "sessionId": "s-big", "pad": "`+strings.Repeat("x", maxClaudeSessionFile)+`"}`)

	got := ClaudeSessions(dir)
	if len(got) != 1 || got[0] != (ClaudeSession{PID: 10, SessionID: "s-10"}) {
		t.Fatalf("sessions = %+v", got)
	}
}

func TestClaudeSessionsWithoutDirectoryIsEmpty(t *testing.T) {
	if got := ClaudeSessions(t.TempDir()); got != nil {
		t.Errorf("sessions = %+v", got)
	}
	if got := ClaudeSessions(""); got != nil {
		t.Errorf("empty dir sessions = %+v", got)
	}
}

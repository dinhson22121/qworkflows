package sessions

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
)

const (
	claudeSessionsDir    = "sessions"
	claudeSessionSuffix  = ".json"
	maxClaudeSessionFile = 64 << 10
)

type ClaudeSession struct {
	PID       int    `json:"pid"`
	SessionID string `json:"sessionId"`
}

func ClaudeSessions(claudeDir string) []ClaudeSession {
	if claudeDir == "" {
		return nil
	}
	dir := filepath.Join(claudeDir, claudeSessionsDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []ClaudeSession
	for _, entry := range entries {
		if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != claudeSessionSuffix {
			continue
		}
		if session, ok := readClaudeSession(filepath.Join(dir, entry.Name())); ok {
			out = append(out, session)
		}
	}
	return out
}

func readClaudeSession(path string) (ClaudeSession, bool) {
	file, err := os.Open(path)
	if err != nil {
		return ClaudeSession{}, false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxClaudeSessionFile))
	if err != nil {
		return ClaudeSession{}, false
	}
	var session ClaudeSession
	if err := json.Unmarshal(data, &session); err != nil {
		return ClaudeSession{}, false
	}
	return session, true
}

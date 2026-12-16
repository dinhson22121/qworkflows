package domain

import (
	"encoding/json"
	"time"
)

const speedFast = "fast"

type rawLine struct {
	Type      string      `json:"type"`
	Timestamp string      `json:"timestamp"`
	Cwd       string      `json:"cwd"`
	GitBranch string      `json:"gitBranch"`
	Message   *rawMessage `json:"message"`
}

type rawMessage struct {
	ID      string          `json:"id"`
	Model   string          `json:"model"`
	Content json.RawMessage `json:"content"`
	Usage   *rawUsage       `json:"usage"`
}

type rawUsage struct {
	InputTokens         int64            `json:"input_tokens"`
	OutputTokens        int64            `json:"output_tokens"`
	CacheReadTokens     int64            `json:"cache_read_input_tokens"`
	CacheCreationTokens int64            `json:"cache_creation_input_tokens"`
	CacheCreation       rawCacheCreation `json:"cache_creation"`
	Speed               string           `json:"speed"`
}

type rawCacheCreation struct {
	OneHourTokens int64 `json:"ephemeral_1h_input_tokens"`
}

func ParseEntry(line []byte) (Entry, bool) {
	var raw rawLine
	if err := json.Unmarshal(line, &raw); err != nil {
		return Entry{}, false
	}
	if raw.Type != RoleUser && raw.Type != RoleAssistant {
		return Entry{}, false
	}
	entry := Entry{
		Role:      raw.Type,
		Cwd:       raw.Cwd,
		GitBranch: raw.GitBranch,
		Timestamp: parseTimestamp(raw.Timestamp),
	}
	if raw.Message != nil {
		entry.MessageID = raw.Message.ID
		entry.Model = raw.Message.Model
		entry.Usage = toTokenUsage(raw.Message.Usage)
		entry.Fast = raw.Message.Usage != nil && raw.Message.Usage.Speed == speedFast
		entry.Blocks = parseContent(raw.Message.Content)
	}
	return entry, true
}

func parseTimestamp(value string) time.Time {
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}
	}
	return parsed
}

func toTokenUsage(raw *rawUsage) *TokenUsage {
	if raw == nil {
		return nil
	}
	usage := TokenUsage{
		Input:           raw.InputTokens,
		Output:          raw.OutputTokens,
		CacheRead:       raw.CacheReadTokens,
		CacheCreation:   raw.CacheCreationTokens,
		CacheCreation1h: raw.CacheCreation.OneHourTokens,
	}
	return &usage
}

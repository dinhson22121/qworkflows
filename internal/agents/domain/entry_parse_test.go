package domain

import (
	"strings"
	"testing"
	"time"
)

func mustParseEntry(t *testing.T, line string) Entry {
	t.Helper()
	entry, ok := ParseEntry([]byte(line))
	if !ok {
		t.Fatalf("ParseEntry(%s) rejected a line that should parse", line)
	}
	return entry
}

func TestParseEntryRejectsInvalidOrIgnoredLines(t *testing.T) {
	tests := []struct {
		name string
		line string
	}{
		{name: "malformed JSON", line: `{"type":"user"`},
		{name: "JSON array instead of object", line: `["user"]`},
		{name: "system type ignored", line: `{"type":"system","timestamp":"2026-01-02T03:04:05Z"}`},
		{name: "summary type ignored", line: `{"type":"summary"}`},
		{name: "missing type", line: `{"message":{}}`},
		{name: "empty line", line: ``},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, ok := ParseEntry([]byte(tt.line)); ok {
				t.Fatalf("ParseEntry(%q) accepted, want rejected", tt.line)
			}
		})
	}
}

func TestParseEntryReadsEnvelopeFields(t *testing.T) {
	line := `{"type":"assistant","timestamp":"2026-01-02T03:04:05.123Z","cwd":"/a/b/proj","gitBranch":"TM-17-x",` +
		`"message":{"id":"msg_1","model":"claude-opus-5-5","content":"hi"}}`

	entry := mustParseEntry(t, line)

	if entry.Role != RoleAssistant || entry.MessageID != "msg_1" || entry.Model != "claude-opus-5-5" {
		t.Fatalf("unexpected role/id/model: %+v", entry)
	}
	if entry.Cwd != "/a/b/proj" || entry.GitBranch != "TM-17-x" {
		t.Fatalf("unexpected cwd/branch: %+v", entry)
	}
	wantTime := time.Date(2026, 1, 2, 3, 4, 5, 123_000_000, time.UTC)
	if !entry.Timestamp.Equal(wantTime) {
		t.Fatalf("Timestamp = %v, want %v", entry.Timestamp, wantTime)
	}
}

func TestParseEntryTimestampHandling(t *testing.T) {
	tests := []struct {
		name      string
		timestamp string
		wantZero  bool
	}{
		{name: "valid RFC3339 with fraction", timestamp: `"2026-01-02T03:04:05.123Z"`, wantZero: false},
		{name: "missing timestamp", timestamp: "", wantZero: true},
		{name: "invalid timestamp", timestamp: `"yesterday"`, wantZero: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			line := `{"type":"user"`
			if tt.timestamp != "" {
				line += `,"timestamp":` + tt.timestamp
			}
			line += `,"message":{"content":"x"}}`

			entry := mustParseEntry(t, line)

			if entry.Timestamp.IsZero() != tt.wantZero {
				t.Fatalf("Timestamp = %v, wantZero=%v", entry.Timestamp, tt.wantZero)
			}
		})
	}
}

func TestParseEntryUsageIsNilWithoutUsageObject(t *testing.T) {
	tests := []struct {
		name      string
		line      string
		wantUsage *TokenUsage
	}{
		{
			name:      "no usage object",
			line:      `{"type":"assistant","message":{"id":"m","content":"x"}}`,
			wantUsage: nil,
		},
		{
			name:      "usage object maps all counters",
			line:      `{"type":"assistant","message":{"id":"m","usage":{"input_tokens":1,"output_tokens":2,"cache_read_input_tokens":3,"cache_creation_input_tokens":4}}}`,
			wantUsage: &TokenUsage{Input: 1, Output: 2, CacheRead: 3, CacheCreation: 4},
		},
		{
			name:      "one hour cache writes are kept apart",
			line:      `{"type":"assistant","message":{"id":"m","usage":{"cache_creation_input_tokens":10,"cache_creation":{"ephemeral_5m_input_tokens":4,"ephemeral_1h_input_tokens":6}}}}`,
			wantUsage: &TokenUsage{CacheCreation: 10, CacheCreation1h: 6},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entry := mustParseEntry(t, tt.line)

			if tt.wantUsage == nil {
				if entry.Usage != nil {
					t.Fatalf("Usage = %+v, want nil", *entry.Usage)
				}
				return
			}
			if entry.Usage == nil || *entry.Usage != *tt.wantUsage {
				t.Fatalf("Usage = %+v, want %+v", entry.Usage, *tt.wantUsage)
			}
		})
	}
}

func TestParseEntryMessageMissingYieldsNoBlocks(t *testing.T) {
	entry := mustParseEntry(t, `{"type":"user","timestamp":"2026-01-02T03:04:05Z"}`)

	if len(entry.Blocks) != 0 || entry.MessageID != "" || entry.Usage != nil {
		t.Fatalf("expected empty message fields, got %+v", entry)
	}
}

func TestParseEntryStringContentBecomesSingleTextBlock(t *testing.T) {
	entry := mustParseEntry(t, `{"type":"user","message":{"content":"hello there"}}`)

	if len(entry.Blocks) != 1 || entry.Blocks[0].Kind != BlockText || entry.Blocks[0].Text != "hello there" {
		t.Fatalf("Blocks = %+v, want one text block", entry.Blocks)
	}
}

func TestParseEntryTruncatesLongStringContent(t *testing.T) {
	long := strings.Repeat("é", MaxContentRunes+10)
	entry := mustParseEntry(t, `{"type":"user","message":{"content":"`+long+`"}}`)

	if got := len([]rune(entry.Blocks[0].Text)); got != MaxContentRunes {
		t.Fatalf("text runes = %d, want %d", got, MaxContentRunes)
	}
}

func TestParseEntryMissingContentYieldsNoBlocks(t *testing.T) {
	entry := mustParseEntry(t, `{"type":"assistant","message":{"id":"m"}}`)

	if len(entry.Blocks) != 0 {
		t.Fatalf("Blocks = %+v, want none", entry.Blocks)
	}
}

func TestParseEntryReadsFastModeFromSpeed(t *testing.T) {
	for speed, want := range map[string]bool{"fast": true, "standard": false, "": false} {
		entry, ok := ParseEntry([]byte(`{"type":"assistant","message":{"id":"m","usage":{"speed":"` + speed + `"}}}`))

		if !ok || entry.Fast != want {
			t.Errorf("speed %q: Fast = %v, ok = %v; want %v", speed, entry.Fast, ok, want)
		}
	}
}

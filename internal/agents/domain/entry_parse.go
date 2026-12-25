package domain

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"time"
)

var (
	stepIndexHint     = []byte(`"step_index"`)
	roleUserHint      = []byte(`"user"`)
	roleAssistantHint = []byte(`"assistant"`)
	aiTitleHint       = []byte(`"ai-title"`)
	customTitleHint   = []byte(`"custom-title"`)
	attachmentHint    = []byte(`"attachment"`)
)

const (
	speedFast           = "fast"
	stopToolUse         = "tool_use"
	interruptedPrefix   = "[Request interrupted"
	localCommandPrefix  = "<local-command"
	slashCommandPrefix  = "<command-"
	shellPassthroughTag = "<bash-"
)

type rawLine struct {
	StepIndex        *int           `json:"step_index"`
	Type             string         `json:"type"`
	IsMeta           bool           `json:"isMeta"`
	IsCompactSummary bool           `json:"isCompactSummary"`
	IsSidechain      bool           `json:"isSidechain"`
	PromptSource     string         `json:"promptSource"`
	Origin           *rawOrigin     `json:"origin"`
	AITitle          string         `json:"aiTitle"`
	CustomTitle      string         `json:"customTitle"`
	Timestamp        string         `json:"timestamp"`
	Cwd              string         `json:"cwd"`
	GitBranch        string         `json:"gitBranch"`
	Message          *rawMessage    `json:"message"`
	Attachment       *rawAttachment `json:"attachment"`
}

type rawMessage struct {
	ID      string          `json:"id"`
	Model   string          `json:"model"`
	Stop    string          `json:"stop_reason"`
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
	return parseEntry(line, false)
}

func ParseEntrySummary(line []byte) (Entry, bool) {
	return parseEntry(line, true)
}

func parseEntry(line []byte, summaryOnly bool) (Entry, bool) {
	if bytes.Contains(line, stepIndexHint) {
		return parseAgyEntry(line)
	}
	if !hasEntryHint(line) {
		return Entry{}, false
	}
	var raw rawLine
	if err := json.Unmarshal(line, &raw); err != nil {
		return Entry{}, false
	}
	if raw.StepIndex != nil {
		return parseAgyEntry(line)
	}
	switch raw.Type {
	case rawTypeAttachment:
		request := queuedRequest(raw)
		return Entry{Request: request}, request != ""
	case rawTypeAITitle:
		return Entry{SessionTitle: titleLine(raw.AITitle)}, true
	case rawTypeRenamed:
		return Entry{SessionTitle: titleLine(raw.CustomTitle), Renamed: true}, true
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
		if summaryOnly {
			entry.Blocks = parseContentSummary(raw.Message.Content, raw.Type == RoleUser)
		} else {
			entry.Blocks = parseContent(raw.Message.Content)
		}
		entry.StopReason = raw.Message.Stop
		entry.EndsTurn = endsTurn(raw.Message.Stop, entry.Blocks)
	}
	if raw.Type == RoleUser {
		entry.StartsTurn, entry.Interrupted = readUserTurn(raw.IsMeta, entry.Blocks)
		if typedByOwner(raw) {
			entry.Request = requestTitle(entry.Blocks)
		}
	}
	return entry, true
}

// Claude Code repeats the stop reason on every line of a message, so only the line with the text closes the turn.
func endsTurn(stopReason string, blocks []Block) bool {
	return stopReason != "" && stopReason != stopToolUse && slices.ContainsFunc(blocks, isTextBlock)
}

func readUserTurn(isMeta bool, blocks []Block) (starts, interrupted bool) {
	index := slices.IndexFunc(blocks, isTextBlock)
	if index < 0 {
		return false, false
	}
	text := blocks[index].Text
	if strings.HasPrefix(text, interruptedPrefix) {
		return false, true
	}
	return !isMeta && !isLocalCommand(text), false
}

func isLocalCommand(text string) bool {
	return strings.HasPrefix(text, localCommandPrefix) ||
		strings.HasPrefix(text, slashCommandPrefix) ||
		strings.HasPrefix(text, shellPassthroughTag)
}

func isTextBlock(block Block) bool { return block.Kind == BlockText }

func parseTimestamp(value string) time.Time {
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}
	}
	return parsed
}

func hasEntryHint(line []byte) bool {
	return bytes.Contains(line, roleUserHint) ||
		bytes.Contains(line, roleAssistantHint) ||
		bytes.Contains(line, aiTitleHint) ||
		bytes.Contains(line, customTitleHint) ||
		bytes.Contains(line, attachmentHint)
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

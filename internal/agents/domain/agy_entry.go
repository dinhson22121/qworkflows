package domain

import (
	"cmp"
	"encoding/json"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	agyUserInput     = "USER_INPUT"
	agySystemMessage = "SYSTEM_MESSAGE"
	agyResponse      = "PLANNER_RESPONSE"
	agyCheckpoint    = "CHECKPOINT"
	agyErrorMessage  = "ERROR_MESSAGE"
	agySourceModel   = "MODEL"
	agySourceOwner   = "USER_EXPLICIT"
	agyStatusError   = "ERROR"
	agyStepPrefix    = "step-"
	agyCompletedAt   = "Completed At: "
	agyCreatedAt     = "Created At: "
	agyRunCommand    = "run_command"
)

var (
	agyUserRequest = regexp.MustCompile(`(?s)<USER_REQUEST>\s*(.*?)\s*</USER_REQUEST>`)
	agySystemText  = regexp.MustCompile(`(?s)<SYSTEM_MESSAGE>\s*(?:\[Message\].*? content=)?(.*?)\s*</SYSTEM_MESSAGE>`)
	agyChangeDir   = regexp.MustCompile(`^\s*cd\s+(?:"(/[^"]+)"|'(/[^']+)'|(/[^\s;&|"']+))`)
)

var agyArgNames = map[string]string{
	"CommandLine": "command", "toolSummary": "description", "Role": "description",
	"Path": "path", "AbsolutePath": "path", "TargetFile": "path", "DirectoryPath": "path", "SearchPath": "path",
	"Query": "query", "Url": "url", "Prompt": "prompt",
}

type agyStep struct {
	StepIndex       int           `json:"step_index"`
	Source          string        `json:"source"`
	Type            string        `json:"type"`
	Status          string        `json:"status"`
	CreatedAt       string        `json:"created_at"`
	Model           string        `json:"model"`
	Content         string        `json:"content"`
	ExitCode        int           `json:"exit_code"`
	InputTokens     int64         `json:"input_tokens"`
	CacheReadTokens int64         `json:"cache_read_tokens"`
	OutputTokens    int64         `json:"output_tokens"`
	ToolCalls       []agyToolCall `json:"tool_calls"`
}

type agyToolCall struct {
	Name string                     `json:"name"`
	Args map[string]json.RawMessage `json:"args"`
}

func parseAgyEntry(line []byte) (Entry, bool) {
	var step agyStep
	if err := json.Unmarshal(line, &step); err != nil {
		return Entry{}, false
	}
	entry := Entry{
		Role:      RoleUser,
		MessageID: agyStepID(step.StepIndex),
		Timestamp: parseTimestamp(step.CreatedAt),
		Model:     step.Model,
		Usage:     agyUsage(step),
	}
	switch step.Type {
	case agyUserInput:
		entry.StartsTurn = true
		entry.Blocks = agyText(unwrap(agyUserRequest, step.Content))
		if step.Source == agySourceOwner {
			entry.Request = requestTitle(entry.Blocks)
		}
	case agySystemMessage:
		entry.StartsTurn = true
		entry.Blocks = agyText(unwrap(agySystemText, step.Content))
	case agyResponse:
		return agyReply(entry, step), true
	case agyErrorMessage:
		entry.Interrupted = true
	case agyCheckpoint:
	default:
		if step.Source != agySourceModel {
			return Entry{}, false
		}
		return agyResult(entry, step), true
	}
	return entry, true
}

func agyReply(entry Entry, step agyStep) Entry {
	entry.Role = RoleAssistant
	entry.Blocks = agyText(step.Content)
	entry.EndsTurn = len(step.ToolCalls) == 0
	for index, call := range step.ToolCalls {
		args := agyArgs(call.Args)
		entry.Blocks = append(entry.Blocks, agyToolBlock(agyStepID(step.StepIndex+1+index), call.Name, args))
		if dir := agyWorkingDir(call.Name, args); dir != "" {
			entry.Cwd = dir
		}
	}
	return entry
}

// The result of the n-th call of a step is always written as the n-th step after it.
func agyResult(entry Entry, step agyStep) Entry {
	text, completed := cutAgyTimes(step.Content)
	if !completed.IsZero() {
		entry.Timestamp = completed
	}
	entry.Blocks = []Block{{
		Kind:      BlockToolResult,
		ToolUseID: entry.MessageID,
		Text:      truncateRedacted(text, MaxContentRunes),
		IsError:   step.Status == agyStatusError || step.ExitCode != 0,
	}}
	return entry
}

func agyToolBlock(id, name string, args map[string]string) Block {
	input, err := json.Marshal(args)
	if err != nil {
		input = nil
	}
	kind := classifyTool(name, args["command"])
	if name == agyRunCommand {
		kind = classifyCommand(args["command"])
	}
	return Block{
		Kind:      BlockToolUse,
		ToolName:  name,
		ToolUseID: id,
		Text:      summarizeInput(input),
		Activity:  kind,
		Detail:    describeInput(name, input),
	}
}

// agy wraps every argument in a string that holds JSON itself.
func agyArgs(raw map[string]json.RawMessage) map[string]string {
	args := make(map[string]string, len(raw))
	for name, value := range raw {
		text := string(value)
		var outer, inner string
		if json.Unmarshal(value, &outer) == nil {
			text = outer
			if json.Unmarshal([]byte(outer), &inner) == nil {
				text = inner
			}
		}
		args[cmp.Or(agyArgNames[name], name)] = text
	}
	return args
}

func agyWorkingDir(name string, args map[string]string) string {
	if name != agyRunCommand {
		return ""
	}
	if found := agyChangeDir.FindStringSubmatch(args["command"]); found != nil {
		return path.Clean(cmp.Or(found[1], found[2], found[3]))
	}
	if dir := args["Cwd"]; path.IsAbs(dir) {
		return path.Clean(dir)
	}
	return ""
}

func agyUsage(step agyStep) *TokenUsage {
	usage := TokenUsage{Input: step.InputTokens, Output: step.OutputTokens, CacheRead: step.CacheReadTokens}
	if usage == (TokenUsage{}) {
		return nil
	}
	return &usage
}

func agyText(text string) []Block {
	if text == "" {
		return nil
	}
	return []Block{{Kind: BlockText, Text: truncateRedacted(text, MaxContentRunes)}}
}

func agyStepID(index int) string { return agyStepPrefix + strconv.Itoa(index) }

func unwrap(pattern *regexp.Regexp, content string) string {
	if found := pattern.FindStringSubmatch(content); found != nil {
		return found[1]
	}
	return content
}

func cutAgyTimes(content string) (text string, completed time.Time) {
	text = content
	for _, prefix := range []string{agyCreatedAt, agyCompletedAt} {
		rest, found := strings.CutPrefix(text, prefix)
		if !found {
			return text, completed
		}
		value, after, _ := strings.Cut(rest, "\n")
		text = after
		if prefix == agyCompletedAt {
			completed = parseTimestamp(value)
		}
	}
	return text, completed
}

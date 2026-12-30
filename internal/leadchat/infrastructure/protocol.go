package infrastructure

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
)

const (
	lineSystem         = "system"
	lineStreamEvent    = "stream_event"
	lineAssistant      = "assistant"
	lineUser           = "user"
	lineControl        = "control_request"
	lineResult         = "result"
	lineControlResp    = "control_response"
	subtypeInit        = "init"
	subtypeCanUseTool  = "can_use_tool"
	eventBlockDelta    = "content_block_delta"
	deltaTextType      = "text_delta"
	blockText          = "text"
	blockToolUse       = "tool_use"
	blockToolResult    = "tool_result"
	maxToolResultRunes = 4000
	keySeparator       = "\x00"
	textKeyPrefix      = "text"
)

type wireLine struct {
	Type      string          `json:"type"`
	Subtype   string          `json:"subtype"`
	SessionID string          `json:"session_id"`
	IsError   bool            `json:"is_error"`
	RequestID string          `json:"request_id"`
	ParentID  string          `json:"parent_tool_use_id"`
	Event     json.RawMessage `json:"event"`
	Message   json.RawMessage `json:"message"`
	Request   json.RawMessage `json:"request"`
	Response  json.RawMessage `json:"response"`
}

type wireEvent struct {
	Type  string `json:"type"`
	Delta struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"delta"`
}

type wireMessage struct {
	ID      string      `json:"id"`
	Content []wireBlock `json:"content"`
}

type wireBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     map[string]any  `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
	IsError   bool            `json:"is_error"`
}

type wireControl struct {
	Subtype   string         `json:"subtype"`
	ToolName  string         `json:"tool_name"`
	Input     map[string]any `json:"input"`
	ToolUseID string         `json:"tool_use_id"`
}

func parseLine(line []byte, seen *dedupeWindow) []application.ProcessEvent {
	var w wireLine
	if err := json.Unmarshal(line, &w); err != nil {
		return nil
	}
	switch w.Type {
	case lineSystem:
		return single(parseSystem(w))
	case lineStreamEvent:
		return markSubagent(single(parseStreamEvent(w.Event)), w.ParentID)
	case lineAssistant, lineUser:
		return markSubagent(parseMessage(w.Type, w.Message, seen), w.ParentID)
	case lineControl:
		return single(parseControl(w))
	case lineControlResp:
		return single(parseControlResponse(w.Response))
	case lineResult:
		return []application.ProcessEvent{{Kind: application.ProcResult, IsError: w.IsError}}
	default:
		return nil
	}
}

func markSubagent(events []application.ProcessEvent, parentID string) []application.ProcessEvent {
	if parentID == "" {
		return events
	}
	for i := range events {
		events[i].FromSubagent = true
	}
	return events
}

func single(ev application.ProcessEvent, ok bool) []application.ProcessEvent {
	if !ok {
		return nil
	}
	return []application.ProcessEvent{ev}
}

func parseSystem(w wireLine) (application.ProcessEvent, bool) {
	if w.Subtype != subtypeInit {
		return application.ProcessEvent{}, false
	}
	return application.ProcessEvent{Kind: application.ProcInit, SessionID: w.SessionID}, true
}

func parseStreamEvent(raw json.RawMessage) (application.ProcessEvent, bool) {
	var ev wireEvent
	if err := json.Unmarshal(raw, &ev); err != nil {
		return application.ProcessEvent{}, false
	}
	if ev.Type != eventBlockDelta || ev.Delta.Type != deltaTextType {
		return application.ProcessEvent{}, false
	}
	return application.ProcessEvent{Kind: application.ProcTextDelta, Text: ev.Delta.Text}, true
}

func parseMessage(lineType string, raw json.RawMessage, seen *dedupeWindow) []application.ProcessEvent {
	var msg wireMessage
	if err := json.Unmarshal(raw, &msg); err != nil {
		return nil
	}
	events := make([]application.ProcessEvent, 0, len(msg.Content))
	for i, block := range msg.Content {
		if isDuplicateText(lineType, msg.ID, i, block, seen) {
			continue
		}
		if ev, ok := blockEvent(lineType, block); ok {
			events = append(events, ev)
		}
	}
	return events
}

func isDuplicateText(lineType, messageID string, index int, block wireBlock, seen *dedupeWindow) bool {
	if lineType != lineAssistant || block.Type != blockText {
		return false
	}
	blockID := strings.Join([]string{textKeyPrefix, messageID, strconv.Itoa(index), block.Text}, keySeparator)
	return seen.markSeen(blockID)
}

func blockEvent(lineType string, block wireBlock) (application.ProcessEvent, bool) {
	switch {
	case lineType == lineAssistant && block.Type == blockText:
		return application.ProcessEvent{Kind: application.ProcAssistantText, Text: block.Text}, true
	case lineType == lineAssistant && block.Type == blockToolUse:
		return application.ProcessEvent{
			Kind:      application.ProcToolUse,
			ToolName:  block.Name,
			ToolUseID: block.ID,
			Input:     block.Input,
		}, true
	case lineType == lineUser && block.Type == blockToolResult:
		return application.ProcessEvent{
			Kind:      application.ProcToolResult,
			ToolUseID: block.ToolUseID,
			Text:      truncateRunes(flattenToolContent(block.Content), maxToolResultRunes),
			IsError:   block.IsError,
		}, true
	default:
		return application.ProcessEvent{}, false
	}
}

func parseControl(w wireLine) (application.ProcessEvent, bool) {
	var req wireControl
	if err := json.Unmarshal(w.Request, &req); err != nil {
		return application.ProcessEvent{}, false
	}
	if req.Subtype != subtypeCanUseTool || w.RequestID == "" {
		return application.ProcessEvent{}, false
	}
	return application.ProcessEvent{
		Kind:      application.ProcPermissionRequest,
		RequestID: w.RequestID,
		ToolName:  req.ToolName,
		ToolUseID: req.ToolUseID,
		Input:     req.Input,
	}, true
}

func parseControlResponse(raw json.RawMessage) (application.ProcessEvent, bool) {
	var resp struct {
		Subtype   string `json:"subtype"`
		RequestID string `json:"request_id"`
		Error     string `json:"error"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil || resp.RequestID != initializeRequestID {
		return application.ProcessEvent{}, false
	}
	if resp.Subtype != subtypeSuccess {
		return application.ProcessEvent{Kind: application.ProcError, Text: resp.Error}, true
	}
	return application.ProcessEvent{Kind: application.ProcReady}, true
}

func flattenToolContent(raw json.RawMessage) string {
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return text
	}
	var blocks []wireBlock
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return ""
	}
	texts := make([]string, 0, len(blocks))
	for _, block := range blocks {
		if block.Type == blockText {
			texts = append(texts, block.Text)
		}
	}
	return strings.Join(texts, "\n")
}

func truncateRunes(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes])
}

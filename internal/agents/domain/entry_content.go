package domain

import (
	"encoding/json"
	"strings"
)

const (
	rawTypeText       = "text"
	rawTypeToolUse    = "tool_use"
	rawTypeToolResult = "tool_result"
	resultJoinSep     = "\n"
)

type rawBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Name      string          `json:"name"`
	ID        string          `json:"id"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
	IsError   bool            `json:"is_error"`
}

func parseContent(raw json.RawMessage) []Block {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return []Block{{Kind: BlockText, Text: truncateRedacted(text, MaxContentRunes)}}
	}
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil {
		return nil
	}
	blocks := make([]Block, 0, len(items))
	for _, item := range items {
		if block, ok := parseBlock(item); ok {
			blocks = append(blocks, block)
		}
	}
	return blocks
}

func parseBlock(raw json.RawMessage) (Block, bool) {
	var item rawBlock
	if err := json.Unmarshal(raw, &item); err != nil {
		return Block{}, false
	}
	switch item.Type {
	case rawTypeText:
		return Block{Kind: BlockText, Text: truncateRedacted(item.Text, MaxContentRunes)}, true
	case rawTypeToolUse:
		return parseToolUse(item), true
	case rawTypeToolResult:
		return Block{
			Kind:      BlockToolResult,
			ToolUseID: item.ToolUseID,
			IsError:   item.IsError,
			Text:      truncateRedacted(resultText(item.Content), MaxContentRunes),
		}, true
	default:
		return Block{}, false
	}
}

func parseToolUse(item rawBlock) Block {
	var input struct {
		Command string `json:"command"`
	}
	_ = json.Unmarshal(item.Input, &input)
	return Block{
		Kind:      BlockToolUse,
		ToolName:  item.Name,
		ToolUseID: item.ID,
		Text:      summarizeInput(item.Input),
		Activity:  classifyTool(item.Name, input.Command),
		Detail:    describeInput(item.Name, item.Input),
	}
}

func resultText(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var items []rawBlock
	if json.Unmarshal(raw, &items) != nil {
		return ""
	}
	texts := make([]string, 0, len(items))
	for _, item := range items {
		if item.Type == rawTypeText {
			texts = append(texts, item.Text)
		}
	}
	return strings.Join(texts, resultJoinSep)
}

package domain

import (
	"encoding/json"
	"hash/fnv"
	"strconv"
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

func parseContentSummary(raw json.RawMessage, isUser bool) []Block {
	if len(raw) == 0 {
		return nil
	}
	if raw[0] == '"' {
		return parseStringSummary(raw, isUser)
	}
	var items []rawBlock
	if json.Unmarshal(raw, &items) != nil {
		return nil
	}
	blocks := make([]Block, 0, len(items))
	for _, item := range items {
		switch item.Type {
		case rawTypeText:
			blocks = append(blocks, summaryTextBlock(item.Text, isUser))
		case rawTypeToolUse:
			blocks = append(blocks, parseToolUseSummary(item))
		case rawTypeToolResult:
			blocks = append(blocks, Block{Kind: BlockToolResult, ToolUseID: item.ToolUseID, IsError: item.IsError})
		}
	}
	return blocks
}

func parseStringSummary(raw json.RawMessage, isUser bool) []Block {
	if !isUser {
		if len(raw) <= 2 {
			return []Block{{Kind: BlockText}}
		}
		return []Block{{Kind: BlockText, Text: summaryTextTag(raw)}}
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return []Block{{Kind: BlockText, Text: truncateRunes(text, MaxContentRunes)}}
	}
	return nil
}

func summaryTextBlock(text string, isUser bool) Block {
	if isUser {
		return Block{Kind: BlockText, Text: truncateRunes(text, MaxContentRunes)}
	}
	if text == "" {
		return Block{Kind: BlockText}
	}
	return Block{Kind: BlockText, Text: summaryTextTag([]byte(text))}
}

func summaryTextTag(data []byte) string {
	h := fnv.New64a()
	_, _ = h.Write(data)
	return strconv.FormatUint(h.Sum64(), 16)
}

func parseToolUseSummary(item rawBlock) Block {
	var input struct {
		Command string `json:"command"`
	}
	_ = json.Unmarshal(item.Input, &input)
	return Block{
		Kind:      BlockToolUse,
		ToolName:  item.Name,
		ToolUseID: item.ID,
		Activity:  classifyTool(item.Name, input.Command),
		Detail:    describeInput(item.Name, item.Input),
	}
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

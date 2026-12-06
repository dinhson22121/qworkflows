package domain

import (
	"encoding/json"
	"fmt"
	"strings"
)

const (
	MaxDetailRunes        = 100000
	detailTruncatedFormat = "[truncated: %d more characters not shown — deny unless you can verify]"
	fileLabelPrefix       = "file: "
	editOldLabel          = "--- old"
	editNewLabel          = "+++ new"
	editIndexFormat       = "edit %d"
	replaceAllKey         = "replace_all"
	writeContentKey       = "content"
	notebookSourceKey     = "new_source"
	editOldKey            = "old_string"
	editNewKey            = "new_string"
	editsKey              = "edits"
	webPromptKey          = "prompt"
)

func Describe(req ToolRequest) string {
	switch req.ToolName {
	case bashTool:
		return stringInput(req.Input, commandInputKey)
	case "Write":
		return joinParts(fileLine(req.Input), stringInput(req.Input, writeContentKey))
	case "Edit":
		return describeEdit(req.Input)
	case "MultiEdit":
		return describeMultiEdit(req.Input)
	case "NotebookEdit":
		return joinParts(fileLine(req.Input), stringInput(req.Input, notebookSourceKey))
	case "WebFetch":
		return joinParts(stringInput(req.Input, urlInputKey), stringInput(req.Input, webPromptKey))
	default:
		return prettyValue(req.Input)
	}
}

func FitDetail(text string) (string, bool) {
	runes := []rune(text)
	if len(runes) <= MaxDetailRunes {
		return text, false
	}
	marker := fmt.Sprintf(detailTruncatedFormat, len(runes)-MaxDetailRunes)
	return string(runes[:MaxDetailRunes]) + "\n" + marker, true
}

func describeEdit(input map[string]any) string {
	return joinParts(fileLine(input), editBlock(input), replaceAllLine(input))
}

func describeMultiEdit(input map[string]any) string {
	edits, ok := input[editsKey].([]any)
	if !ok {
		return prettyValue(input)
	}
	parts := []string{fileLine(input)}
	for index, raw := range edits {
		parts = append(parts, fmt.Sprintf(editIndexFormat, index+1), editValueBlock(raw))
	}
	return joinParts(parts...)
}

func editValueBlock(raw any) string {
	edit, ok := raw.(map[string]any)
	if !ok {
		return prettyValue(raw)
	}
	return editBlock(edit)
}

func editBlock(input map[string]any) string {
	return joinParts(editOldLabel, stringInput(input, editOldKey), editNewLabel, stringInput(input, editNewKey))
}

func replaceAllLine(input map[string]any) string {
	if flag, _ := input[replaceAllKey].(bool); flag {
		return replaceAllKey + ": true"
	}
	return ""
}

func fileLine(input map[string]any) string {
	return fileLabelPrefix + filePathInput(input)
}

func joinParts(parts ...string) string {
	kept := make([]string, 0, len(parts))
	for _, part := range parts {
		if part != "" {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, "\n")
}

func prettyValue(value any) string {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Sprint(value)
	}
	return string(encoded)
}

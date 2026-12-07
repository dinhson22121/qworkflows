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
	notebookUnsetValue    = "(unset)"
	editOldKey            = "old_string"
	editNewKey            = "new_string"
	editsKey              = "edits"
	webPromptKey          = "prompt"
)

var (
	notebookRequiredKeys = []string{"edit_mode", "cell_type"}
	notebookOptionalKeys = []string{"cell_id", "cell_number"}
)

func Describe(req ToolRequest) string {
	return escapeHiddenChars(describeText(req))
}

func describeText(req ToolRequest) string {
	switch req.ToolName {
	case bashTool:
		return stringInput(req.Input, commandInputKey)
	case "Write":
		return joinParts(fileLine(req.ToolName, req.Input), stringInput(req.Input, writeContentKey))
	case "Edit":
		return describeEdit(req.ToolName, req.Input)
	case "MultiEdit":
		return describeMultiEdit(req.ToolName, req.Input)
	case "NotebookEdit":
		return joinParts(fileLine(req.ToolName, req.Input), notebookLines(req.Input), stringInput(req.Input, notebookSourceKey))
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

func describeEdit(tool string, input map[string]any) string {
	return joinParts(fileLine(tool, input), editBlock(input), replaceAllLine(input))
}

func describeMultiEdit(tool string, input map[string]any) string {
	edits, ok := input[editsKey].([]any)
	if !ok {
		return prettyValue(input)
	}
	parts := []string{fileLine(tool, input)}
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

func fileLine(tool string, input map[string]any) string {
	return fileLabelPrefix + targetPath(tool, input)
}

func notebookLines(input map[string]any) string {
	parts := make([]string, 0, len(notebookRequiredKeys)+len(notebookOptionalKeys))
	for _, key := range notebookRequiredKeys {
		parts = append(parts, notebookKeyLine(input, key))
	}
	for _, key := range notebookOptionalKeys {
		if _, present := input[key]; present {
			parts = append(parts, notebookKeyLine(input, key))
		}
	}
	return joinParts(parts...)
}

func notebookKeyLine(input map[string]any, key string) string {
	value, present := input[key]
	if !present {
		return key + ": " + notebookUnsetValue
	}
	return fmt.Sprintf("%s: %v", key, value)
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

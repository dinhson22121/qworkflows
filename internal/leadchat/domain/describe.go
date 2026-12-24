package domain

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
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
	filePathKey           = "file_path"
	otherParamsLabel      = "+ other parameters"
	sensitiveMarker       = "! "
	continuationIndent    = "  "
)

type valueKind int

const (
	kindText valueKind = iota
	kindFlag
	kindList
	kindAny
)

type shape map[string]valueKind

var (
	notebookRequiredKeys = []string{"edit_mode", "cell_type"}
	notebookOptionalKeys = []string{"cell_id", "cell_number"}
	sensitiveKeyPattern  = regexp.MustCompile(`(?i)sandbox|permission|dangerous|bypass|skip`)
	bashShape            = shape{commandInputKey: kindText}
	writeShape           = shape{filePathKey: kindText, writeContentKey: kindText}
	editEntryShape       = shape{editOldKey: kindText, editNewKey: kindText, replaceAllKey: kindFlag}
	editShape            = shape{filePathKey: kindText, editOldKey: kindText, editNewKey: kindText, replaceAllKey: kindFlag}
	multiEditShape       = shape{filePathKey: kindText, editsKey: kindList}
	notebookShape        = shape{
		"notebook_path":   kindText,
		"edit_mode":       kindText,
		"cell_type":       kindText,
		"cell_id":         kindText,
		"cell_number":     kindAny,
		notebookSourceKey: kindText,
	}
	webShape = shape{urlInputKey: kindText, webPromptKey: kindText}
)

func Describe(req ToolRequest) string {
	return escapeHiddenChars(describeText(req))
}

func describeText(req ToolRequest) string {
	input := req.Input
	switch req.ToolName {
	case bashTool:
		return card(input, bashShape, shownValue(input, bashShape, commandInputKey))
	case "Write":
		return card(input, writeShape, fileLine(req.ToolName, input, writeShape), shownValue(input, writeShape, writeContentKey))
	case "Edit":
		return card(input, editShape, fileLine(req.ToolName, input, editShape), editBody(input, editShape))
	case "MultiEdit":
		return describeMultiEdit(req.ToolName, input)
	case "NotebookEdit":
		return card(input, notebookShape, fileLine(req.ToolName, input, notebookShape), notebookLines(input), shownValue(input, notebookShape, notebookSourceKey))
	case "WebFetch":
		return card(input, webShape, shownValue(input, webShape, urlInputKey), shownValue(input, webShape, webPromptKey))
	default:
		return card(input, shape{})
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

func card(input map[string]any, s shape, body ...string) string {
	sensitive, other := s.otherLines(input)
	parts := append(sensitive, body...)
	if len(other) > 0 {
		parts = append(parts, otherParamsLabel)
		parts = append(parts, other...)
	}
	return joinParts(parts...)
}

func (s shape) shows(input map[string]any, key string) bool {
	value, present := input[key]
	kind, known := s[key]
	return present && known && kind.matches(value)
}

func (k valueKind) matches(value any) bool {
	switch k {
	case kindText:
		_, ok := value.(string)
		return ok
	case kindFlag:
		_, ok := value.(bool)
		return ok
	case kindList:
		_, ok := value.([]any)
		return ok
	default:
		return true
	}
}

func (s shape) otherLines(input map[string]any) (sensitive, other []string) {
	for _, key := range slices.Sorted(maps.Keys(input)) {
		if s.shows(input, key) {
			continue
		}
		if sensitiveKeyPattern.MatchString(key) {
			sensitive = append(sensitive, sensitiveMarker+keyLine(key, input[key]))
			continue
		}
		other = append(other, keyLine(key, input[key]))
	}
	return sensitive, other
}

func keyLine(key string, value any) string {
	text := strings.ReplaceAll(formatValue(value), "\n", "\n"+continuationIndent)
	return escapeKey(key) + ": " + text
}

func escapeKey(key string) string {
	quoted := strconv.Quote(key)
	return quoted[1 : len(quoted)-1]
}

func shownValue(input map[string]any, s shape, key string) string {
	if !s.shows(input, key) {
		return ""
	}
	return formatValue(input[key])
}

func labeledValue(input map[string]any, s shape, key string) string {
	if !s.shows(input, key) {
		return ""
	}
	return key + ": " + formatValue(input[key])
}

func formatValue(value any) string {
	if text, ok := value.(string); ok {
		return text
	}
	return prettyValue(value)
}

func describeMultiEdit(tool string, input map[string]any) string {
	parts := []string{fileLine(tool, input, multiEditShape)}
	edits, _ := input[editsKey].([]any)
	for index, raw := range edits {
		parts = append(parts, fmt.Sprintf(editIndexFormat, index+1), editValueBlock(raw))
	}
	return card(input, multiEditShape, parts...)
}

func editValueBlock(raw any) string {
	edit, ok := raw.(map[string]any)
	if !ok {
		return prettyValue(raw)
	}
	return card(edit, editEntryShape, editBody(edit, editEntryShape))
}

func editBody(input map[string]any, s shape) string {
	return joinParts(
		editOldLabel,
		shownValue(input, s, editOldKey),
		editNewLabel,
		shownValue(input, s, editNewKey),
		labeledValue(input, s, replaceAllKey),
	)
}

func fileLine(tool string, input map[string]any, s shape) string {
	key := toolPathKeys[tool]
	if _, present := input[key]; present && !s.shows(input, key) {
		return ""
	}
	return fileLabelPrefix + stringInput(input, key)
}

func notebookLines(input map[string]any) string {
	parts := make([]string, 0, len(notebookRequiredKeys)+len(notebookOptionalKeys))
	for _, key := range notebookRequiredKeys {
		parts = append(parts, notebookKeyLine(input, key))
	}
	for _, key := range notebookOptionalKeys {
		if _, present := input[key]; present {
			parts = append(parts, labeledValue(input, notebookShape, key))
		}
	}
	return joinParts(parts...)
}

func notebookKeyLine(input map[string]any, key string) string {
	if _, present := input[key]; !present {
		return key + ": " + notebookUnsetValue
	}
	return labeledValue(input, notebookShape, key)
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

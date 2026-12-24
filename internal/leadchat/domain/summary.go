package domain

import (
	"slices"
	"strings"

	"github.com/dinhson22121/qworkflows/internal/shared/sensitive"
)

const (
	maxSummaryRunes = 300
	redactSpanRunes = 4096
	truncationMark  = "…"
	urlInputKey     = "url"
	commandInputKey = "command"
)

func Summarize(req ToolRequest) string {
	return SummarizeText(summaryText(req))
}

func SummarizeText(text string) string {
	return SummarizeTextRedacted(text, keepText)
}

func SummarizeRedacted(req ToolRequest, redact func(string) string) string {
	return SummarizeTextRedacted(summaryText(req), redact)
}

func SummarizeTextRedacted(text string, redact func(string) string) string {
	normalized := escapeHiddenChars(strings.Join(strings.Fields(text), " "))
	return Truncate(redact(prefixRunes(normalized, maxSummaryRunes+redactSpanRunes)), maxSummaryRunes)
}

func keepText(text string) string {
	return text
}

func prefixRunes(text string, limit int) string {
	count := 0
	for index := range text {
		if count == limit {
			return text[:index]
		}
		count++
	}
	return text
}

func Truncate(text string, limit int) string {
	if limit <= 0 {
		return ""
	}
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit-1]) + truncationMark
}

func summaryText(req ToolRequest) string {
	switch req.ToolName {
	case bashTool:
		return stringInput(req.Input, commandInputKey)
	case "Write", "Edit", "MultiEdit", "NotebookEdit", "Read", "NotebookRead":
		return targetPath(req.ToolName, req.Input)
	case "WebFetch":
		return stringInput(req.Input, urlInputKey)
	case QuestionTool:
		return firstQuestionText(req)
	default:
		return genericSummary(req)
	}
}

func genericSummary(req ToolRequest) string {
	for _, key := range shareableKeys(req.Input) {
		if value := stringInput(req.Input, key); value != "" {
			return req.ToolName + " " + value
		}
	}
	return req.ToolName
}

func shareableKeys(input map[string]any) []string {
	keys := make([]string, 0, len(input))
	for key := range input {
		if !sensitive.IsKey(key) {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	return keys
}

func stringInput(input map[string]any, key string) string {
	value, _ := input[key].(string)
	return value
}

func firstQuestionText(req ToolRequest) string {
	questions, ok := ParseQuestions(req.Input)
	if !ok {
		return genericSummary(req)
	}
	return questions[0].Text
}

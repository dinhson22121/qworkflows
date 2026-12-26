package domain

import (
	"bytes"
	"encoding/json"
	"path"
	"strings"
)

const (
	MaxContentRunes = 20000
	MaxSummaryRunes = 300
	MaxDetailRunes  = 120
	redactSpanRunes = 4096
)

var summaryFields = []string{"command", "file_path", "path", "pattern", "url", "description", "prompt", "query"}

var detailFields = []string{"description", "file_path", "path", "pattern", "query", "url", "command", "skill"}

func truncateRunes(s string, limit int) string {
	count := 0
	for index := range s {
		if count == limit {
			return s[:index]
		}
		count++
	}
	return s
}

func summarizeInput(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err == nil {
		if value := firstSummaryField(fields); value != "" {
			return truncateRedacted(value, MaxSummaryRunes)
		}
	}
	return truncateRedacted(compactJSON(raw), MaxSummaryRunes)
}

func describeInput(tool string, raw json.RawMessage) string {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return ""
	}
	detail := firstField(fields, detailFields)
	if detail == "" {
		return tool
	}
	if path.IsAbs(detail) && !strings.ContainsAny(detail, " \n") {
		detail = path.Base(detail)
	}
	firstLine, _, _ := strings.Cut(strings.TrimSpace(Redact(plainText(detail))), "\n")
	return truncateRunes(firstLine, MaxDetailRunes)
}

func truncateRedacted(s string, limit int) string {
	window := truncateRunes(s, limit+redactSpanRunes)
	return truncateRunes(Redact(plainText(window)), limit)
}

func firstSummaryField(fields map[string]json.RawMessage) string {
	return firstField(fields, summaryFields)
}

func firstField(fields map[string]json.RawMessage, keys []string) string {
	for _, key := range keys {
		var value string
		if json.Unmarshal(fields[key], &value) == nil && value != "" {
			return value
		}
	}
	return ""
}

func compactJSON(raw json.RawMessage) string {
	var buffer bytes.Buffer
	if err := json.Compact(&buffer, raw); err != nil {
		return string(raw)
	}
	return buffer.String()
}

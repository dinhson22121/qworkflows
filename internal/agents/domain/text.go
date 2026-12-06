package domain

import (
	"bytes"
	"encoding/json"
)

const (
	MaxContentRunes = 20000
	MaxSummaryRunes = 300
)

var summaryFields = []string{"command", "file_path", "path", "pattern", "url", "description", "prompt", "query"}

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
			return truncateRunes(value, MaxSummaryRunes)
		}
	}
	return truncateRunes(compactJSON(raw), MaxSummaryRunes)
}

func firstSummaryField(fields map[string]json.RawMessage) string {
	for _, key := range summaryFields {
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

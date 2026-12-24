package domain

import (
	"strings"
	"testing"
)

func TestSummarize(t *testing.T) {
	tests := []struct {
		name string
		req  ToolRequest
		want string
	}{
		{"bash command", ToolRequest{ToolName: "Bash", Input: map[string]any{"command": "ls -la"}}, "ls -la"},
		{"bash newlines collapsed", ToolRequest{ToolName: "Bash", Input: map[string]any{"command": "ls\n  -la\r\n"}}, "ls -la"},
		{"write path", ToolRequest{ToolName: "Write", Input: map[string]any{"file_path": "/p/a.go", "content": "x"}}, "/p/a.go"},
		{"edit path", ToolRequest{ToolName: "Edit", Input: map[string]any{"file_path": "a.go"}}, "a.go"},
		{"multi edit path", ToolRequest{ToolName: "MultiEdit", Input: map[string]any{"file_path": "m.go"}}, "m.go"},
		{"notebook edit path", ToolRequest{ToolName: "NotebookEdit", Input: map[string]any{"notebook_path": "n.ipynb"}}, "n.ipynb"},
		{"read path", ToolRequest{ToolName: "Read", Input: map[string]any{"file_path": "r.go"}}, "r.go"},
		{"question shows its first text", ToolRequest{ToolName: QuestionTool, Input: questionInput(validQuestion())}, "Deploy to prod?"},
		{"web fetch url", ToolRequest{ToolName: "WebFetch", Input: map[string]any{"url": "https://example.com/x"}}, "https://example.com/x"},
		{"generic first sorted string", ToolRequest{ToolName: "mcp__x__y", Input: map[string]any{"zeta": "last", "alpha": "first"}}, "mcp__x__y first"},
		{"generic skips non string", ToolRequest{ToolName: "Custom", Input: map[string]any{"count": 3, "label": "tag"}}, "Custom tag"},
		{"generic no string", ToolRequest{ToolName: "Custom", Input: map[string]any{"count": 3}}, "Custom"},
		{"nil input", ToolRequest{ToolName: "Custom"}, "Custom"},
		{"missing command", ToolRequest{ToolName: "Bash"}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Summarize(tc.req); got != tc.want {
				t.Fatalf("Summarize() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSummarizeTruncatesToLimit(t *testing.T) {
	long := strings.Repeat("ä", 500)
	got := Summarize(ToolRequest{ToolName: "Bash", Input: map[string]any{"command": long}})
	runes := []rune(got)
	if len(runes) != maxSummaryRunes {
		t.Fatalf("rune length = %d, want %d", len(runes), maxSummaryRunes)
	}
	if runes[len(runes)-1] != '…' {
		t.Fatalf("last rune = %q, want ellipsis", runes[len(runes)-1])
	}
}

func TestTruncate(t *testing.T) {
	tests := []struct {
		name  string
		text  string
		limit int
		want  string
	}{
		{"within limit", "abc", 3, "abc"},
		{"over limit", "abcd", 3, "ab…"},
		{"limit one", "abcd", 1, "…"},
		{"zero limit", "abcd", 0, ""},
		{"negative limit", "abcd", -1, ""},
		{"multibyte counted as runes", "ééé", 2, "é…"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Truncate(tc.text, tc.limit); got != tc.want {
				t.Fatalf("Truncate(%q, %d) = %q, want %q", tc.text, tc.limit, got, tc.want)
			}
		})
	}
}

func TestGenericSummarySkipsSensitiveKeys(t *testing.T) {
	sensitiveKeys := []string{
		"api" + "_key",
		"api" + "-key",
		"API" + "KEY",
		"access" + "_" + "token",
		"private" + "Key",
		"client" + "_" + "cookie",
		"Authori" + "zation",
		"db" + "pass" + "word",
		"pass" + "wd",
		"user" + "_session",
		"cre" + "dentials",
		"my" + "secret",
		"auth",
		"pw" + "d",
		"db" + "_pass",
		"key",
		"bear" + "er",
		"api" + "." + "key",
	}
	for _, key := range sensitiveKeys {
		t.Run(key, func(t *testing.T) {
			value := strings.Repeat("v", 12)
			req := ToolRequest{ToolName: "mcp__x__y", Input: map[string]any{key: value, "query": "hello"}}
			if got := Summarize(req); got != "mcp__x__y hello" {
				t.Fatalf("Summarize() = %q, want only the query argument", got)
			}
		})
	}
}

func TestGenericSummaryOmitsToolNameWhenOnlySensitiveKeysPresent(t *testing.T) {
	key := "api" + "_key"
	req := ToolRequest{ToolName: "mcp__x__y", Input: map[string]any{key: strings.Repeat("v", 12)}}
	if got := Summarize(req); got != "mcp__x__y" {
		t.Fatalf("Summarize() = %q, want bare tool name", got)
	}
}

func TestSummarizeEscapesHiddenCharacters(t *testing.T) {
	command := "echo hi " + string(rune(0x202e)) + "; ls"
	got := Summarize(ToolRequest{ToolName: "Bash", Input: map[string]any{"command": command}})
	if strings.ContainsRune(got, rune(0x202e)) || !strings.Contains(got, "\\u202E") {
		t.Fatalf("summary = %q, want escaped bidi", got)
	}
}

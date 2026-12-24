package domain

import (
	"strings"
	"testing"
)

func TestDescribePerToolPreservesFullInput(t *testing.T) {
	tests := []struct {
		name string
		req  ToolRequest
		want string
	}{
		{
			name: "bash keeps multiline command",
			req:  ToolRequest{ToolName: "Bash", Input: map[string]any{"command": "echo a\n\ncurl x"}},
			want: "echo a\n\ncurl x",
		},
		{
			name: "write keeps path and full content",
			req:  ToolRequest{ToolName: "Write", Input: map[string]any{"file_path": "a.go", "content": "line1\nline2"}},
			want: "file: a.go\nline1\nline2",
		},
		{
			name: "edit shows old and new",
			req:  ToolRequest{ToolName: "Edit", Input: map[string]any{"file_path": "a.go", "old_string": "x", "new_string": "y"}},
			want: "file: a.go\n--- old\nx\n+++ new\ny",
		},
		{
			name: "edit flags replace all",
			req:  ToolRequest{ToolName: "Edit", Input: map[string]any{"file_path": "a.go", "old_string": "x", "new_string": "y", "replace_all": true}},
			want: "file: a.go\n--- old\nx\n+++ new\ny\nreplace_all: true",
		},
		{
			name: "multi edit lists every edit",
			req: ToolRequest{ToolName: "MultiEdit", Input: map[string]any{"file_path": "a.go", "edits": []any{
				map[string]any{"old_string": "a", "new_string": "b"},
				map[string]any{"old_string": "c", "new_string": "d"},
			}}},
			want: "file: a.go\nedit 1\n--- old\na\n+++ new\nb\nedit 2\n--- old\nc\n+++ new\nd",
		},
		{
			name: "multi edit malformed edits falls back to json",
			req:  ToolRequest{ToolName: "MultiEdit", Input: map[string]any{"file_path": "a.go", "edits": "oops"}},
			want: "file: a.go\n+ other parameters\nedits: oops",
		},
		{
			name: "multi edit non object entry is shown as json",
			req: ToolRequest{ToolName: "MultiEdit", Input: map[string]any{"file_path": "a.go", "edits": []any{
				"raw entry",
			}}},
			want: "file: a.go\nedit 1\n\"raw entry\"",
		},
		{
			name: "notebook shows mode, cell type and new source",
			req:  ToolRequest{ToolName: "NotebookEdit", Input: map[string]any{"notebook_path": "nb.ipynb", "new_source": "print(1)\n"}},
			want: "file: nb.ipynb\nedit_mode: (unset)\ncell_type: (unset)\nprint(1)\n",
		},
		{
			name: "notebook shows optional cell identifiers when present",
			req: ToolRequest{ToolName: "NotebookEdit", Input: map[string]any{
				"notebook_path": "nb.ipynb", "edit_mode": "replace", "cell_type": "code",
				"cell_id": "c-1", "cell_number": 3.0, "new_source": "x",
			}},
			want: "file: nb.ipynb\nedit_mode: replace\ncell_type: code\ncell_id: c-1\ncell_number: 3\nx",
		},
		{
			name: "notebook edit ignores file_path key",
			req:  ToolRequest{ToolName: "NotebookEdit", Input: map[string]any{"file_path": "other.py", "notebook_path": "nb.ipynb", "new_source": "x"}},
			want: "file: nb.ipynb\nedit_mode: (unset)\ncell_type: (unset)\nx\n+ other parameters\nfile_path: other.py",
		},
		{
			name: "web fetch shows url and prompt",
			req:  ToolRequest{ToolName: "WebFetch", Input: map[string]any{"url": "https://example.com", "prompt": "summarize"}},
			want: "https://example.com\nsummarize",
		},
		{
			name: "bash shows sensitive parameter first",
			req:  ToolRequest{ToolName: "Bash", Input: map[string]any{"command": "npm test", "dangerouslyDisableSandbox": true}},
			want: "! dangerouslyDisableSandbox: true\nnpm test",
		},
		{
			name: "bash lists other parameters sorted by key",
			req: ToolRequest{ToolName: "Bash", Input: map[string]any{
				"command": "npm test", "timeout": 5000.0, "run_in_background": true, "description": "run tests",
			}},
			want: "npm test\n+ other parameters\ndescription: run tests\nrun_in_background: true\ntimeout: 5000",
		},
		{
			name: "bash non string command is listed as other parameter",
			req:  ToolRequest{ToolName: "Bash", Input: map[string]any{"command": 42.0}},
			want: "+ other parameters\ncommand: 42",
		},
		{
			name: "bash empty string command still shown",
			req:  ToolRequest{ToolName: "Bash", Input: map[string]any{"command": "", "extra": ""}},
			want: "+ other parameters\nextra: ",
		},
		{
			name: "write non string path is listed as other parameter",
			req:  ToolRequest{ToolName: "Write", Input: map[string]any{"file_path": 42.0, "content": "c"}},
			want: "c\n+ other parameters\nfile_path: 42",
		},
		{
			name: "write lists second path key as other parameter",
			req:  ToolRequest{ToolName: "Write", Input: map[string]any{"file_path": "a.go", "path": "b.go", "content": "c"}},
			want: "file: a.go\nc\n+ other parameters\npath: b.go",
		},
		{
			name: "edit shows false replace all",
			req:  ToolRequest{ToolName: "Edit", Input: map[string]any{"file_path": "a.go", "old_string": "x", "new_string": "y", "replace_all": false}},
			want: "file: a.go\n--- old\nx\n+++ new\ny\nreplace_all: false",
		},
		{
			name: "edit string replace all is listed as other parameter",
			req:  ToolRequest{ToolName: "Edit", Input: map[string]any{"file_path": "a.go", "old_string": "x", "new_string": "y", "replace_all": "true"}},
			want: "file: a.go\n--- old\nx\n+++ new\ny\n+ other parameters\nreplace_all: true",
		},
		{
			name: "multi edit lists unknown and typed-wrong keys per edit",
			req: ToolRequest{ToolName: "MultiEdit", Input: map[string]any{"file_path": "a.go", "edits": []any{
				map[string]any{"old_string": "a", "new_string": "b", "replace_all": true, "note": "x"},
			}}},
			want: "file: a.go\nedit 1\n--- old\na\n+++ new\nb\nreplace_all: true\n+ other parameters\nnote: x",
		},
		{
			name: "multi edit with sensitive key puts it first in its edit",
			req: ToolRequest{ToolName: "MultiEdit", Input: map[string]any{"file_path": "a.go", "edits": []any{
				map[string]any{"old_string": "a", "new_string": "b", "skip_check": true},
			}}},
			want: "file: a.go\nedit 1\n! skip_check: true\n--- old\na\n+++ new\nb",
		},
		{
			name: "key with line break is escaped",
			req:  ToolRequest{ToolName: "Bash", Input: map[string]any{"command": "ls", "a\nb: evil": "x"}},
			want: "ls\n+ other parameters\na\\nb: evil: x",
		},
		{
			name: "multi line other value is indented under its key",
			req:  ToolRequest{ToolName: "Bash", Input: map[string]any{"command": "ls", "note": "a\nb"}},
			want: "ls\n+ other parameters\nnote: a\n  b",
		},
		{
			name: "structured other value is pretty json",
			req:  ToolRequest{ToolName: "Bash", Input: map[string]any{"command": "ls", "opts": map[string]any{"b": 2.0, "a": true}}},
			want: "ls\n+ other parameters\nopts: {\n    \"a\": true,\n    \"b\": 2\n  }",
		},
		{
			name: "unknown tool lists every key",
			req:  ToolRequest{ToolName: "mcp__x__y", Input: map[string]any{"b": 2.0, "a": "one"}},
			want: "+ other parameters\na: one\nb: 2",
		},
		{
			name: "unknown tool puts sensitive key first",
			req:  ToolRequest{ToolName: "mcp__x__y", Input: map[string]any{"bypass_mode": "on", "a": "one"}},
			want: "! bypass_mode: on\n+ other parameters\na: one",
		},
		{
			name: "unknown tool with hidden char in key is escaped",
			req:  ToolRequest{ToolName: "mcp__x__y", Input: map[string]any{"a\u200bb": 1.0}},
			want: "+ other parameters\na\\u200bb: 1",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Describe(tc.req); got != tc.want {
				t.Fatalf("Describe() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFitDetailKeepsShortTextUntouched(t *testing.T) {
	got, truncated := FitDetail("short\ntext")

	if truncated || got != "short\ntext" {
		t.Fatalf("FitDetail() = %q, %v", got, truncated)
	}
}

func TestFitDetailAtExactLimitIsNotTruncated(t *testing.T) {
	text := strings.Repeat("a", MaxDetailRunes)

	got, truncated := FitDetail(text)

	if truncated || got != text {
		t.Fatalf("exact limit should pass through, truncated=%v", truncated)
	}
}

func TestFitDetailAppendsExplicitMarkerWhenOverLimit(t *testing.T) {
	const extra = 7
	text := strings.Repeat("é", MaxDetailRunes+extra)

	got, truncated := FitDetail(text)

	if !truncated {
		t.Fatal("expected truncated=true")
	}
	wantMarker := "\n[truncated: 7 more characters not shown — deny unless you can verify]"
	if !strings.HasSuffix(got, wantMarker) {
		t.Fatalf("missing marker, tail=%q", got[len(got)-100:])
	}
	if strings.Count(got, "é") != MaxDetailRunes {
		t.Fatalf("kept %d runes, want %d", strings.Count(got, "é"), MaxDetailRunes)
	}
}

func TestDescribeLargeWriteIsTruncatedWithoutSilence(t *testing.T) {
	content := strings.Repeat("x", MaxDetailRunes+1)
	req := ToolRequest{ToolName: "Write", Input: map[string]any{"file_path": "big.txt", "content": content}}

	got, truncated := FitDetail(Describe(req))

	if !truncated || !strings.Contains(got, "[truncated: ") {
		t.Fatalf("large write not marked as truncated: truncated=%v", truncated)
	}
}

func TestDescribeLargeUnknownKeyExceedsDetailLimit(t *testing.T) {
	hidden := strings.Repeat("\u200b", MaxDetailRunes/2)
	req := ToolRequest{ToolName: "Bash", Input: map[string]any{"command": "ls", "extra": hidden}}

	_, truncated := FitDetail(Describe(req))

	if !truncated {
		t.Fatal("large unknown parameter must exceed the detail limit after escaping")
	}
}

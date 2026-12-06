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
			want: "{\n  \"edits\": \"oops\",\n  \"file_path\": \"a.go\"\n}",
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
			want: "file: nb.ipynb\nedit_mode: (unset)\ncell_type: (unset)\nx",
		},
		{
			name: "web fetch shows url and prompt",
			req:  ToolRequest{ToolName: "WebFetch", Input: map[string]any{"url": "https://example.com", "prompt": "summarize"}},
			want: "https://example.com\nsummarize",
		},
		{
			name: "unknown tool shows sorted json",
			req:  ToolRequest{ToolName: "mcp__x__y", Input: map[string]any{"b": 2, "a": "one"}},
			want: "{\n  \"a\": \"one\",\n  \"b\": 2\n}",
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

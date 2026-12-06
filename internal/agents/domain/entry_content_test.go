package domain

import (
	"strings"
	"testing"
)

func contentLine(content string) string {
	return `{"type":"assistant","message":{"id":"m","content":` + content + `}}`
}

func TestParseEntrySkipsThinkingAndUnknownBlocks(t *testing.T) {
	tests := []struct {
		name      string
		content   string
		wantKinds []BlockKind
	}{
		{
			name:      "thinking skipped between text blocks",
			content:   `[{"type":"thinking","thinking":"secret"},{"type":"text","text":"answer"}]`,
			wantKinds: []BlockKind{BlockText},
		},
		{
			name:      "unknown block type skipped",
			content:   `[{"type":"image","source":{}},{"type":"text","text":"x"}]`,
			wantKinds: []BlockKind{BlockText},
		},
		{
			name:      "malformed item skipped",
			content:   `["not-an-object",{"type":"text","text":"ok"}]`,
			wantKinds: []BlockKind{BlockText},
		},
		{
			name:      "non-array non-string content yields no blocks",
			content:   `42`,
			wantKinds: nil,
		},
		{
			name:      "empty array yields no blocks",
			content:   `[]`,
			wantKinds: []BlockKind{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entry := mustParseEntry(t, contentLine(tt.content))

			if len(entry.Blocks) != len(tt.wantKinds) {
				t.Fatalf("Blocks = %+v, want kinds %v", entry.Blocks, tt.wantKinds)
			}
			for index, kind := range tt.wantKinds {
				if entry.Blocks[index].Kind != kind {
					t.Fatalf("block %d kind = %q, want %q", index, entry.Blocks[index].Kind, kind)
				}
			}
		})
	}
}

func TestParseEntryToolUseSummaryPrefersKnownFields(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantText string
	}{
		{name: "command field", input: `{"command":"ls -la"}`, wantText: "ls -la"},
		{name: "file_path field", input: `{"file_path":"/a/b.go"}`, wantText: "/a/b.go"},
		{name: "command beats file_path by field order", input: `{"file_path":"/a","command":"ls"}`, wantText: "ls"},
		{name: "empty command falls through to next field", input: `{"command":"","pattern":"*.go"}`, wantText: "*.go"},
		{name: "non-string known field ignored", input: `{"command":5,"url":"https://x"}`, wantText: "https://x"},
		{name: "unknown fields compact to JSON", input: `{"alpha": 1,  "beta":[true]}`, wantText: `{"alpha":1,"beta":[true]}`},
		{name: "non-object input compacts", input: `["a", "b"]`, wantText: `["a","b"]`},
		{name: "null input compacts to null", input: `null`, wantText: `null`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			line := contentLine(`[{"type":"tool_use","id":"toolu_1","name":"Bash","input":` + tt.input + `}]`)

			entry := mustParseEntry(t, line)

			block := entry.Blocks[0]
			if block.Kind != BlockToolUse || block.ToolName != "Bash" || block.ToolUseID != "toolu_1" {
				t.Fatalf("unexpected tool block: %+v", block)
			}
			if block.Text != tt.wantText {
				t.Fatalf("Text = %q, want %q", block.Text, tt.wantText)
			}
		})
	}
}

func TestParseEntryToolUseWithoutInputHasEmptySummary(t *testing.T) {
	entry := mustParseEntry(t, contentLine(`[{"type":"tool_use","id":"t","name":"Noop"}]`))

	if entry.Blocks[0].Text != "" {
		t.Fatalf("Text = %q, want empty", entry.Blocks[0].Text)
	}
}

func TestParseEntryToolUseSummaryTruncatesToLimit(t *testing.T) {
	long := strings.Repeat("x", MaxSummaryRunes+50)
	entry := mustParseEntry(t, contentLine(`[{"type":"tool_use","id":"t","name":"Bash","input":{"command":"`+long+`"}}]`))

	if got := len([]rune(entry.Blocks[0].Text)); got != MaxSummaryRunes {
		t.Fatalf("summary runes = %d, want %d", got, MaxSummaryRunes)
	}
}

func TestParseEntryToolResultTextForms(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		isError  string
		wantText string
		wantErr  bool
	}{
		{name: "string content", content: `"done"`, isError: "false", wantText: "done"},
		{
			name:     "array of text items joined with newline",
			content:  `[{"type":"text","text":"line one"},{"type":"image"},{"type":"text","text":"line two"}]`,
			isError:  "false",
			wantText: "line one\nline two",
		},
		{name: "array with no text items is empty", content: `[{"type":"image"}]`, isError: "false", wantText: ""},
		{name: "missing content is empty", content: `null`, isError: "false", wantText: ""},
		{name: "error flag set", content: `"boom"`, isError: "true", wantText: "boom", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			line := contentLine(`[{"type":"tool_result","tool_use_id":"toolu_1","content":` + tt.content + `,"is_error":` + tt.isError + `}]`)

			entry := mustParseEntry(t, line)

			block := entry.Blocks[0]
			if block.Kind != BlockToolResult || block.ToolUseID != "toolu_1" {
				t.Fatalf("unexpected result block: %+v", block)
			}
			if block.Text != tt.wantText || block.IsError != tt.wantErr {
				t.Fatalf("Text=%q IsError=%v, want Text=%q IsError=%v", block.Text, block.IsError, tt.wantText, tt.wantErr)
			}
		})
	}
}

func TestParseEntryToolResultMissingContentIsEmpty(t *testing.T) {
	entry := mustParseEntry(t, contentLine(`[{"type":"tool_result","tool_use_id":"t"}]`))

	if entry.Blocks[0].Text != "" {
		t.Fatalf("Text = %q, want empty", entry.Blocks[0].Text)
	}
}

func TestParseEntryToolResultTruncatesLongOutput(t *testing.T) {
	long := strings.Repeat("y", MaxContentRunes+1)
	entry := mustParseEntry(t, contentLine(`[{"type":"tool_result","tool_use_id":"t","content":"`+long+`"}]`))

	if got := len([]rune(entry.Blocks[0].Text)); got != MaxContentRunes {
		t.Fatalf("result runes = %d, want %d", got, MaxContentRunes)
	}
}

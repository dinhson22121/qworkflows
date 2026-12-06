package domain

import (
	"fmt"
	"testing"
)

const (
	toolLineCommand = `{"type":"assistant","timestamp":"2026-01-02T03:00:00Z","message":{"id":"m1","content":[{"type":"tool_use","id":"toolu_1","name":"Bash","input":{"command":"ls"}}]}}`
	resultLineOK    = `{"type":"user","timestamp":"2026-01-02T03:00:01Z","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_1","content":"a.txt"}]}}`
	resultLineError = `{"type":"user","timestamp":"2026-01-02T03:00:02Z","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_1","content":"boom","is_error":true}]}}`
)

func TestApplyEntryCreatesMessagesForTextBlocks(t *testing.T) {
	tests := []struct {
		name      string
		line      string
		wantRole  string
		wantText  string
		wantCount int
	}{
		{
			name:      "user text",
			line:      `{"type":"user","timestamp":"2026-01-02T03:00:00Z","message":{"content":"hello"}}`,
			wantRole:  RoleUser,
			wantText:  "hello",
			wantCount: 1,
		},
		{
			name:      "assistant text block",
			line:      `{"type":"assistant","message":{"id":"m","content":[{"type":"text","text":"done"}]}}`,
			wantRole:  RoleAssistant,
			wantText:  "done",
			wantCount: 1,
		},
		{
			name:      "empty text skipped",
			line:      `{"type":"assistant","message":{"id":"m","content":[{"type":"text","text":""}]}}`,
			wantCount: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lead := NewLead("s", "-p")

			changed := lead.ApplyEntry(mustParseEntry(t, tt.line))

			if len(changed) != tt.wantCount {
				t.Fatalf("changed = %d messages, want %d", len(changed), tt.wantCount)
			}
			if tt.wantCount == 0 {
				return
			}
			if changed[0].Role != tt.wantRole || changed[0].Text != tt.wantText || changed[0].Seq != 1 {
				t.Fatalf("unexpected message: %+v", changed[0])
			}
		})
	}
}

func TestToolUseCreatesToolMessageAndResultAttaches(t *testing.T) {
	lead := NewLead("s", "-p")

	created := lead.ApplyEntry(mustParseEntry(t, toolLineCommand))
	updated := lead.ApplyEntry(mustParseEntry(t, resultLineOK))

	if len(created) != 1 || created[0].Role != RoleTool || created[0].ToolName != "Bash" || created[0].Text != "ls" {
		t.Fatalf("created = %+v, want one tool message", created)
	}
	if created[0].HasResult {
		t.Fatal("tool message reports a result before the result line arrived")
	}
	if len(updated) != 1 || !updated[0].HasResult || updated[0].Result != "a.txt" || updated[0].IsError {
		t.Fatalf("updated = %+v, want attached successful result", updated)
	}
	if updated[0].Seq != created[0].Seq {
		t.Fatalf("updated Seq = %d, want original %d", updated[0].Seq, created[0].Seq)
	}
}

func TestToolResultWithErrorFlagAttachesIsError(t *testing.T) {
	lead := NewLead("s", "-p")
	lead.ApplyEntry(mustParseEntry(t, toolLineCommand))

	updated := lead.ApplyEntry(mustParseEntry(t, resultLineError))

	if len(updated) != 1 || !updated[0].IsError || updated[0].Result != "boom" {
		t.Fatalf("updated = %+v, want error result", updated)
	}
}

func TestToolResultWithoutMatchingToolIsIgnored(t *testing.T) {
	tests := []struct {
		name  string
		block Block
	}{
		{name: "no tool message with that id", block: Block{Kind: BlockToolResult, ToolUseID: "toolu_missing", Text: "x"}},
		{name: "empty tool use id", block: Block{Kind: BlockToolResult, Text: "x"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lead := NewLead("s", "-p")
			lead.ApplyEntry(mustParseEntry(t, toolLineCommand))

			changed := lead.ApplyEntry(Entry{Role: RoleUser, Blocks: []Block{tt.block}})

			if len(changed) != 0 {
				t.Fatalf("changed = %+v, want none", changed)
			}
			if lead.Messages[0].HasResult {
				t.Fatal("unrelated tool message was modified")
			}
		})
	}
}

func TestUnknownBlockKindCreatesNoMessage(t *testing.T) {
	lead := NewLead("s", "-p")

	changed := lead.ApplyEntry(Entry{Role: RoleAssistant, Blocks: []Block{{Kind: BlockKind("weird"), Text: "x"}}})

	if len(changed) != 0 || len(lead.Messages) != 0 {
		t.Fatalf("changed=%+v messages=%+v, want none", changed, lead.Messages)
	}
}

func TestMessageSequenceIsMonotonic(t *testing.T) {
	lead := NewLead("s", "-p")

	first := lead.ApplyEntry(Entry{Role: RoleUser, Blocks: []Block{{Kind: BlockText, Text: "a"}, {Kind: BlockText, Text: "b"}}})
	second := lead.ApplyEntry(Entry{Role: RoleAssistant, Blocks: []Block{{Kind: BlockText, Text: "c"}}})

	seqs := []int64{first[0].Seq, first[1].Seq, second[0].Seq}
	want := []int64{1, 2, 3}
	for index := range want {
		if seqs[index] != want[index] {
			t.Fatalf("seqs = %v, want %v", seqs, want)
		}
	}
}

func TestRepeatedAssistantLineIsAppliedOnce(t *testing.T) {
	lead := NewLead("s", "-p")
	line := mustParseEntry(t, toolLineCommand)

	for range 3 {
		lead.ApplyEntry(line)
	}

	if len(lead.Messages) != 1 {
		t.Fatalf("messages = %d, want 1", len(lead.Messages))
	}
}

func TestRepeatedAssistantLineAddsOnlyNewBlocks(t *testing.T) {
	lead := NewLead("s", "-p")
	lead.ApplyEntry(mustParseEntry(t, `{"type":"assistant","message":{"id":"m1","content":[{"type":"text","text":"hello"}]}}`))

	changed := lead.ApplyEntry(mustParseEntry(t, `{"type":"assistant","message":{"id":"m1","content":[`+
		`{"type":"text","text":"hello"},{"type":"tool_use","id":"toolu_9","name":"Read","input":{"file_path":"/home/alice/a.go"}}]}}`))

	if len(changed) != 1 || changed[0].ToolName != "Read" {
		t.Fatalf("changed = %+v, want only the new tool message", changed)
	}
	if len(lead.Messages) != 2 {
		t.Fatalf("messages = %d, want 2", len(lead.Messages))
	}
}

func TestRepeatedToolResultLineDoesNotDuplicateMessage(t *testing.T) {
	lead := NewLead("s", "-p")
	lead.ApplyEntry(mustParseEntry(t, toolLineCommand))

	lead.ApplyEntry(mustParseEntry(t, resultLineOK))
	lead.ApplyEntry(mustParseEntry(t, resultLineOK))

	if len(lead.Messages) != 1 || lead.Messages[0].Result != "a.txt" {
		t.Fatalf("messages = %+v, want one tool message with result", lead.Messages)
	}
}

func TestEntriesWithoutMessageIdAreNotDeduplicated(t *testing.T) {
	lead := NewLead("s", "-p")
	entry := Entry{Role: RoleUser, Blocks: []Block{{Kind: BlockText, Text: "again"}}}

	lead.ApplyEntry(entry)
	lead.ApplyEntry(entry)

	if len(lead.Messages) != 2 {
		t.Fatalf("messages = %d, want 2", len(lead.Messages))
	}
}

func TestMessagesAreCappedAndOldestDropped(t *testing.T) {
	lead := NewLead("s", "-p")
	total := MaxMessages + 10

	for index := range total {
		lead.ApplyEntry(Entry{Role: RoleUser, Blocks: []Block{{Kind: BlockText, Text: fmt.Sprintf("m%d", index)}}})
	}

	if len(lead.Messages) != MaxMessages {
		t.Fatalf("len(Messages) = %d, want %d", len(lead.Messages), MaxMessages)
	}
	if lead.Messages[0].Seq != 11 || lead.Messages[0].Text != "m10" {
		t.Fatalf("oldest kept = %+v, want seq 11 text m10", lead.Messages[0])
	}
	if lead.Messages[MaxMessages-1].Seq != int64(total) {
		t.Fatalf("newest Seq = %d, want %d", lead.Messages[MaxMessages-1].Seq, total)
	}
}

func TestResultForDroppedToolMessageIsIgnored(t *testing.T) {
	lead := NewLead("s", "-p")
	lead.ApplyEntry(mustParseEntry(t, toolLineCommand))
	for index := range MaxMessages {
		lead.ApplyEntry(Entry{Role: RoleUser, Blocks: []Block{{Kind: BlockText, Text: fmt.Sprintf("filler %d", index)}}})
	}

	changed := lead.ApplyEntry(mustParseEntry(t, resultLineOK))

	if len(changed) != 0 {
		t.Fatalf("changed = %+v, want none after the tool message was dropped", changed)
	}
}

func TestReturnedMessagesAreCopies(t *testing.T) {
	lead := NewLead("s", "-p")
	changed := lead.ApplyEntry(Entry{Role: RoleUser, Blocks: []Block{{Kind: BlockText, Text: "original"}}})

	changed[0].Text = "mutated by caller"

	if lead.Messages[0].Text != "original" {
		t.Fatalf("stored message changed through returned copy: %q", lead.Messages[0].Text)
	}
}

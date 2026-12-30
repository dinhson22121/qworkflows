package application

import (
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

func TestSubagentEventsEmitNothingToTheLeadChat(t *testing.T) {
	h := newHarness(t)
	_, sub := h.startAndInit()

	h.proc.emit(ProcessEvent{Kind: ProcAssistantText, Text: "sub text", FromSubagent: true})
	h.proc.emit(ProcessEvent{Kind: ProcToolUse, ToolName: "Read", ToolUseID: "tu-s", FromSubagent: true})
	h.proc.emit(ProcessEvent{Kind: ProcToolResult, ToolUseID: "tu-s", Text: "file", FromSubagent: true})
	h.proc.emit(ProcessEvent{Kind: ProcTextDelta, Text: "sub delta", FromSubagent: true})
	h.proc.emit(ProcessEvent{Kind: ProcWarning, Text: "sync"})

	if ev := nextEvent(t, sub.Live); ev.Kind != domain.EventStatus || ev.Text != "sync" {
		t.Fatalf("first event after subagent lines = %+v, want the sync status", ev)
	}
}

func TestSubagentTextKeepsLeadPartialAnswer(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	h.proc.emit(ProcessEvent{Kind: ProcTextDelta, Text: strings.Repeat("word ", 40)})
	nextKind(t, sub.Live, domain.EventAssistantDelta)

	h.proc.emit(ProcessEvent{Kind: ProcAssistantText, Text: "sub answer", FromSubagent: true})
	h.proc.emit(ProcessEvent{Kind: ProcWarning, Text: "sync"})
	nextKind(t, sub.Live, domain.EventStatus)

	if joined := joinedDeltaText(h.replayLen(info.ID)); joined == "" {
		t.Fatal("lead partial answer was lost after a subagent text line")
	}
}

func TestSubagentDeltaDoesNotFlushHeldLeadText(t *testing.T) {
	h := newHarness(t)
	info, _ := h.startAndInit()
	h.proc.emit(ProcessEvent{Kind: ProcTextDelta, Text: "unfinished words"})
	waitFor(t, "lead text held", func() bool { return h.heldText(info.ID) == "unfinished words" })

	h.proc.emit(ProcessEvent{Kind: ProcAssistantText, Text: "sub", FromSubagent: true})
	h.proc.emit(ProcessEvent{Kind: ProcTextDelta, Text: "!"})
	waitFor(t, "lead delta after subagent line", func() bool { return h.heldText(info.ID) == "unfinished words!" })
	if n := len(deltaEvents(h.replayLen(info.ID))); n != 0 {
		t.Fatalf("held lead text was released by a subagent line: %d deltas", n)
	}
}

func TestSubagentToolResultStillSettlesApprovalAudit(t *testing.T) {
	h := newHarness(t)
	h.startAndInit()
	h.proc.emit(ProcessEvent{Kind: ProcPermissionRequest, RequestID: "r1", ToolName: "Read", ToolUseID: "tu-3", Input: map[string]any{"file_path": "main.go"}})
	h.proc.emit(ProcessEvent{Kind: ProcToolResult, ToolUseID: "tu-3", Text: "boom", IsError: true, FromSubagent: true})

	waitFor(t, "result audit entry", func() bool { return len(h.audit.snapshot()) == 2 })
	if result := h.audit.snapshot()[1]; result.Result != resultError {
		t.Fatalf("result audit = %+v", result)
	}
}

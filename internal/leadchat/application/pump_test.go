package application

import (
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

func TestPumpInitSetsCLISessionAndIdle(t *testing.T) {
	h := newHarness(t)
	info := h.start()
	sub := h.subscribe(info.ID, 0)

	h.proc.emit(ProcessEvent{Kind: ProcInit, SessionID: "cli-42"})

	if status := nextKind(t, sub.Live, domain.EventStatus); status.Text != "ready" {
		t.Fatalf("status = %q", status.Text)
	}
	got := h.infoOf(info.ID)
	if got.CLISessionID != "cli-42" || got.State != domain.StateIdle {
		t.Fatalf("info = %+v", got)
	}
}

func TestPumpReadyAcceptsAMessageBeforeTheCLISessionStarts(t *testing.T) {
	h := newHarness(t)
	info := h.start()
	sub := h.subscribe(info.ID, 0)

	h.proc.emit(ProcessEvent{Kind: ProcReady})

	if status := nextKind(t, sub.Live, domain.EventStatus); status.Text != "ready" {
		t.Fatalf("status = %q", status.Text)
	}
	sendTurn(t, h, info.ID)
}

func TestPumpForwardsTextAndToolEventsRedacted(t *testing.T) {
	h := newHarnessWithRedactor(t, func(s string) string { return strings.ReplaceAll(s, "hunter2", "***") })
	_, sub := h.startAndInit()

	h.proc.emit(ProcessEvent{Kind: ProcTextDelta, Text: "par hunter2"})
	h.proc.emit(ProcessEvent{Kind: ProcAssistantText, Text: "full hunter2"})
	h.proc.emit(ProcessEvent{Kind: ProcToolUse, ToolName: "Bash", ToolUseID: "tu-1", Input: map[string]any{"command": "echo hunter2"}})

	delta := nextKind(t, sub.Live, domain.EventAssistantDelta)
	assistant := nextKind(t, sub.Live, domain.EventAssistant)
	tool := nextKind(t, sub.Live, domain.EventTool)

	if delta.Text != "par ***" || assistant.Text != "full ***" {
		t.Fatalf("delta=%q assistant=%q", delta.Text, assistant.Text)
	}
	if tool.ToolName != "Bash" || tool.ToolUseID != "tu-1" || tool.Summary != "echo ***" {
		t.Fatalf("tool = %+v", tool)
	}
}

func TestPumpToolResultTruncatedRedactedAndAuditedOnApprovedUse(t *testing.T) {
	h := newHarnessWithRedactor(t, func(s string) string { return strings.ReplaceAll(s, "hunter2", "***") })
	_, sub := h.startAndInit()
	h.proc.emit(ProcessEvent{Kind: ProcPermissionRequest, RequestID: "r1", ToolName: "Read", ToolUseID: "tu-9", Input: map[string]any{"file_path": "main.go"}})
	long := strings.Repeat("a", toolResultRunes+50) + " hunter2"
	h.proc.emit(ProcessEvent{Kind: ProcToolResult, ToolUseID: "tu-9", Text: long})

	ev := nextKind(t, sub.Live, domain.EventToolResult)

	if strings.Contains(ev.Text, "hunter2") || len([]rune(ev.Text)) > toolResultRunes {
		t.Fatalf("tool result not truncated/redacted: len=%d", len([]rune(ev.Text)))
	}
	waitFor(t, "result audit entry", func() bool { return len(h.audit.snapshot()) == 2 })
	if result := h.audit.snapshot()[1]; result.Result != resultOK || result.Outcome != domain.AuditAutoAllow {
		t.Fatalf("result audit = %+v", result)
	}
}

func TestPumpErrorToolResultAuditedAsError(t *testing.T) {
	h := newHarness(t)
	h.startAndInit()
	h.proc.emit(ProcessEvent{Kind: ProcPermissionRequest, RequestID: "r1", ToolName: "Read", ToolUseID: "tu-2", Input: map[string]any{"file_path": "main.go"}})
	h.proc.emit(ProcessEvent{Kind: ProcToolResult, ToolUseID: "tu-2", Text: "boom", IsError: true})

	waitFor(t, "result audit entry", func() bool { return len(h.audit.snapshot()) == 2 })
	if result := h.audit.snapshot()[1]; result.Result != resultError {
		t.Fatalf("result audit = %+v", result)
	}
}

func TestPumpUnapprovedToolResultIsNotAudited(t *testing.T) {
	h := newHarness(t)
	_, sub := h.startAndInit()
	h.proc.emit(ProcessEvent{Kind: ProcToolResult, ToolUseID: "unknown", Text: "ok"})

	nextKind(t, sub.Live, domain.EventToolResult)
	if n := len(h.audit.snapshot()); n != 0 {
		t.Fatalf("audit entries = %d, want 0", n)
	}
}

func TestPumpResultMarksIdle(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	mustSend(t, h, info.ID, "hi")
	nextKind(t, sub.Live, domain.EventUser)
	h.proc.emit(ProcessEvent{Kind: ProcResult})

	nextKind(t, sub.Live, domain.EventStatus)
	if got := h.infoOf(info.ID).State; got != domain.StateIdle {
		t.Fatalf("state = %s, want idle", got)
	}
}

func TestPumpExitStopsSessionAndClosesSubscribers(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()

	h.proc.emit(ProcessEvent{Kind: ProcExited})

	if status := nextKind(t, sub.Live, domain.EventStatus); status.Text != "stopped" {
		t.Fatalf("status = %q", status.Text)
	}
	waitClosed(t, sub.Live)
	if got := h.infoOf(info.ID).State; got != domain.StateStopped {
		t.Fatalf("state = %s, want stopped", got)
	}
	if !h.proc.isClosed() {
		t.Fatal("process not closed after exit")
	}
}

func TestPumpChannelCloseStopsSession(t *testing.T) {
	h := newHarness(t)
	info, _ := h.startAndInit()

	_ = h.proc.Close()

	waitFor(t, "stopped state", func() bool { return h.infoOf(info.ID).State == domain.StateStopped })
}

func TestPumpCloseErrorAppendsEvent(t *testing.T) {
	h := newHarness(t)
	h.proc.closeErr = errFake
	info, _ := h.startAndInit()

	h.proc.emit(ProcessEvent{Kind: ProcExited})

	waitFor(t, "close error event", func() bool {
		return countEvents(h.replayLen(info.ID), domain.EventError, "failed to close lead process") == 1
	})
}

func TestEventSequenceIsMonotonicAndCapped(t *testing.T) {
	h := newHarness(t)
	info, _ := h.startAndInit()
	const deltas = EventHistory + 50
	for range deltas {
		h.proc.emit(ProcessEvent{Kind: ProcAssistantText, Text: "x"})
	}
	lastSeq := int64(deltas + 1)
	waitFor(t, "all deltas processed", func() bool {
		replay := h.replayLen(info.ID)
		return len(replay) == EventHistory && replay[len(replay)-1].Seq == lastSeq
	})

	replay := h.replayLen(info.ID)
	if replay[0].Seq != lastSeq-EventHistory+1 {
		t.Fatalf("first retained seq = %d, want %d", replay[0].Seq, lastSeq-EventHistory+1)
	}
	for i := 1; i < len(replay); i++ {
		if replay[i].Seq != replay[i-1].Seq+1 {
			t.Fatalf("seq gap at %d: %d -> %d", i, replay[i-1].Seq, replay[i].Seq)
		}
	}
}

func TestPumpMapsProcErrorAndWarningToChatEvents(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()

	h.proc.emit(ProcessEvent{Kind: ProcWarning, Text: CodeLineTooLargeSkipped})
	h.proc.emit(ProcessEvent{Kind: ProcError, Text: CodeLineTooLarge})

	warning := nextKind(t, sub.Live, domain.EventStatus)
	failure := nextKind(t, sub.Live, domain.EventError)
	if warning.Text != CodeLineTooLargeSkipped || failure.Text != CodeLineTooLarge {
		t.Fatalf("warning=%q error=%q", warning.Text, failure.Text)
	}
	h.proc.emit(ProcessEvent{Kind: ProcExited})
	waitFor(t, "session stopped after error", func() bool { return h.infoOf(info.ID).State == domain.StateStopped })
}

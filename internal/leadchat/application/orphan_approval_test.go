package application

import (
	"testing"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

func TestTurnEndRecordsApprovedToolWithoutResultOnce(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	sendTurn(t, h, info.ID)
	askBash(h, "r1")
	nextKind(t, sub.Live, domain.EventPermission)
	if err := decide(h, info.ID, "r1", true); err != nil {
		t.Fatalf("DecidePermission: %v", err)
	}

	h.proc.emit(ProcessEvent{Kind: ProcResult})
	waitFor(t, "orphan approval audit", func() bool { return len(h.audit.snapshot()) == 2 })
	if entry := h.audit.snapshot()[1]; entry.Result != resultNoResult || entry.Outcome != domain.AuditAllow {
		t.Fatalf("orphan audit = %+v", entry)
	}

	h.proc.emit(ProcessEvent{Kind: ProcToolResult, ToolUseID: "tu-r1", Text: "late"})
	nextKind(t, sub.Live, domain.EventToolResult)
	if n := len(h.audit.snapshot()); n != 2 {
		t.Fatalf("audit entries = %d after late result, want 2", n)
	}
}

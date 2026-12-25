package application

import (
	"sync"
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

func approvedBashWithoutResult(t *testing.T) (*harness, SessionInfo) {
	t.Helper()
	h := newHarness(t)
	info, sub := h.startAndInit()
	sendTurn(t, h, info.ID)
	askBash(h, "r1")
	nextKind(t, sub.Live, domain.EventPermission)
	if err := decide(h, info.ID, "r1", true); err != nil {
		t.Fatalf("DecidePermission: %v", err)
	}
	return h, info
}

func orphanEntries(h *harness) int {
	count := 0
	for _, entry := range h.audit.snapshot() {
		if entry.Result == resultNoResult {
			count++
		}
	}
	return count
}

func TestProcessExitRecordsApprovedToolWithoutResult(t *testing.T) {
	h, _ := approvedBashWithoutResult(t)

	h.proc.emit(ProcessEvent{Kind: ProcExited})

	waitFor(t, "orphan approval audit", func() bool { return orphanEntries(h) == 1 })
}

func TestExitStopAndShutdownTogetherRecordTheOrphanOnce(t *testing.T) {
	h, info := approvedBashWithoutResult(t)
	var group sync.WaitGroup
	h.proc.emit(ProcessEvent{Kind: ProcExited})
	for _, stop := range []func(){
		func() { _ = StopLead{Sessions: h.sessions}.Execute(testUser, info.ID) },
		h.sessions.StopAll,
	} {
		group.Add(1)
		go func() {
			defer group.Done()
			stop()
		}()
	}
	group.Wait()

	waitFor(t, "orphan approval audit", func() bool { return orphanEntries(h) > 0 })
	h.sessions.StopAll()
	if n := orphanEntries(h); n != 1 {
		t.Fatalf("orphan entries = %d, want 1", n)
	}
}

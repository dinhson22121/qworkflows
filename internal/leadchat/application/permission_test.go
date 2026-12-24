package application

import (
	"errors"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

const denyWriteOutside = "write outside project directory"

func askBash(h *harness, requestID string) {
	h.proc.emit(ProcessEvent{
		Kind:      ProcPermissionRequest,
		RequestID: requestID,
		ToolName:  "Bash",
		ToolUseID: "tu-" + requestID,
		Input:     map[string]any{"command": "rm -rf build"},
	})
}

func autoAllowRead(h *harness, requestID string) {
	h.proc.emit(ProcessEvent{
		Kind:      ProcPermissionRequest,
		RequestID: requestID,
		ToolName:  "Read",
		ToolUseID: "tu-" + requestID,
		Input:     map[string]any{"file_path": "main.go"},
	})
}

func decide(h *harness, id, requestID string, allow bool) error {
	return DecidePermission{Sessions: h.sessions}.Execute(testUser, id, requestID, allow)
}

func TestPermissionAutoAllowRespondsAndAudits(t *testing.T) {
	h := newHarness(t)
	h.startAndInit()

	autoAllowRead(h, "r1")

	waitFor(t, "auto-allow audit", func() bool { return len(h.audit.snapshot()) == 1 })
	if got := h.proc.responded(); len(got) != 1 || got[0] != (fakeResponse{"r1", true, ""}) {
		t.Fatalf("responses = %+v", got)
	}
	entry := h.audit.snapshot()[0]
	if entry.Outcome != domain.AuditAutoAllow || entry.By != byPolicy || entry.User != testUser || entry.Tool != "Read" || entry.Summary != "main.go" {
		t.Fatalf("audit = %+v", entry)
	}
}

func TestPermissionAutoDenyRespondsWithReason(t *testing.T) {
	h := newHarness(t)
	_, sub := h.startAndInit()

	h.proc.emit(ProcessEvent{Kind: ProcPermissionRequest, RequestID: "r1", ToolName: "Write", ToolUseID: "tu-1", Input: map[string]any{"file_path": "/etc/passwd"}})

	if status := nextKind(t, sub.Live, domain.EventStatus); status.Text != denyWriteOutside {
		t.Fatalf("status = %q", status.Text)
	}
	if got := h.proc.responded(); len(got) != 1 || got[0] != (fakeResponse{"r1", false, denyWriteOutside}) {
		t.Fatalf("responses = %+v", got)
	}
	if entry := h.audit.snapshot()[0]; entry.Outcome != domain.AuditAutoDeny || entry.By != byPolicy {
		t.Fatalf("audit = %+v", entry)
	}
}

func TestPermissionAskThenAllow(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	sendTurn(t, h, info.ID)
	askBash(h, "r1")

	ev := nextKind(t, sub.Live, domain.EventPermission)
	if ev.RequestID != "r1" || ev.ToolName != "Bash" || ev.Summary != "rm -rf build" {
		t.Fatalf("permission event = %+v", ev)
	}
	if got := h.infoOf(info.ID); got.State != domain.StateWaitingApproval || len(got.PendingIDs) != 1 || got.PendingIDs[0] != "r1" {
		t.Fatalf("info = %+v", got)
	}

	if err := decide(h, info.ID, "r1", true); err != nil {
		t.Fatalf("DecidePermission: %v", err)
	}

	if got := h.proc.responded(); len(got) != 1 || got[0] != (fakeResponse{"r1", true, ""}) {
		t.Fatalf("responses = %+v", got)
	}
	if entry := h.audit.snapshot()[0]; entry.Outcome != domain.AuditAllow || entry.By != byUser || entry.User != testUser {
		t.Fatalf("audit = %+v", entry)
	}
	if decided := nextKind(t, sub.Live, domain.EventPermissionDecided); decided.Decision != string(domain.AuditAllow) {
		t.Fatalf("decided = %+v", decided)
	}
	if got := h.infoOf(info.ID).State; got != domain.StateBusy {
		t.Fatalf("state = %s, want busy", got)
	}
}

func TestPermissionAskThenDeny(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	askBash(h, "r1")
	nextKind(t, sub.Live, domain.EventPermission)

	if err := decide(h, info.ID, "r1", false); err != nil {
		t.Fatalf("DecidePermission: %v", err)
	}

	if got := h.proc.responded(); len(got) != 1 || got[0] != (fakeResponse{"r1", false, reasonDeniedByUser}) {
		t.Fatalf("responses = %+v", got)
	}
	if entry := h.audit.snapshot()[0]; entry.Outcome != domain.AuditDeny || entry.By != byUser {
		t.Fatalf("audit = %+v", entry)
	}
}

func TestPermissionDecisionDeliveredExactlyOnce(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	askBash(h, "r1")
	nextKind(t, sub.Live, domain.EventPermission)
	if err := decide(h, info.ID, "r1", true); err != nil {
		t.Fatalf("first decision: %v", err)
	}

	if err := decide(h, info.ID, "r1", false); !errors.Is(err, ErrUnknownRequest) {
		t.Fatalf("second decision err = %v, want ErrUnknownRequest", err)
	}
	if n := len(h.proc.responded()); n != 1 {
		t.Fatalf("responses = %d, want 1", n)
	}
}

func TestPermissionDecideErrors(t *testing.T) {
	h := newHarness(t)
	info := h.start()

	if err := decide(h, "missing", "r1", true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown session err = %v", err)
	}
	if err := decide(h, info.ID, "nope", true); !errors.Is(err, ErrUnknownRequest) {
		t.Fatalf("unknown request err = %v", err)
	}
}

func TestPermissionTimeoutDeniesAndAudits(t *testing.T) {
	h := newHarness(t)
	h.sessions.approvalTimeout = 20 * time.Millisecond
	info, sub := h.startAndInit()

	askBash(h, "r1")

	if decided := nextKind(t, sub.Live, domain.EventPermissionDecided); decided.Decision != string(domain.AuditTimeout) {
		t.Fatalf("decided = %+v", decided)
	}
	if got := h.proc.responded(); len(got) != 1 || got[0] != (fakeResponse{"r1", false, reasonApprovalTimeout}) {
		t.Fatalf("responses = %+v", got)
	}
	if entry := h.audit.snapshot()[0]; entry.Outcome != domain.AuditTimeout || entry.By != bySystem || entry.User != testUser {
		t.Fatalf("audit = %+v", entry)
	}
	if err := decide(h, info.ID, "r1", true); !errors.Is(err, ErrUnknownRequest) {
		t.Fatalf("decision after timeout err = %v", err)
	}
}

func TestPermissionStopCancelsPendingWithoutResponding(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	askBash(h, "r1")
	nextKind(t, sub.Live, domain.EventPermission)

	if err := (StopLead{Sessions: h.sessions}).Execute(testUser, info.ID); err != nil {
		t.Fatalf("StopLead: %v", err)
	}

	if n := len(h.proc.responded()); n != 0 {
		t.Fatalf("responses after stop = %d, want 0", n)
	}
	if entry := h.audit.snapshot()[0]; entry.Outcome != domain.AuditCancelled || entry.By != byUser || entry.User != testUser {
		t.Fatalf("audit = %+v", entry)
	}
	if got := h.infoOf(info.ID); got.State != domain.StateStopped || len(got.PendingIDs) != 0 {
		t.Fatalf("info = %+v", got)
	}
}

func TestPermissionProcessExitCancelsPendingAsSystem(t *testing.T) {
	h := newHarness(t)
	_, sub := h.startAndInit()
	askBash(h, "r1")
	nextKind(t, sub.Live, domain.EventPermission)

	h.proc.emit(ProcessEvent{Kind: ProcExited})

	waitFor(t, "cancelled audit", func() bool { return len(h.audit.snapshot()) == 1 })
	if entry := h.audit.snapshot()[0]; entry.Outcome != domain.AuditCancelled || entry.By != bySystem {
		t.Fatalf("audit = %+v", entry)
	}
}

func TestPermissionStateWaitsUntilAllPendingResolved(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	sendTurn(t, h, info.ID)
	askBash(h, "r1")
	askBash(h, "r2")
	nextKind(t, sub.Live, domain.EventPermission)
	nextKind(t, sub.Live, domain.EventPermission)

	if err := decide(h, info.ID, "r1", true); err != nil {
		t.Fatalf("decide r1: %v", err)
	}
	if got := h.infoOf(info.ID).State; got != domain.StateWaitingApproval {
		t.Fatalf("state after first decision = %s", got)
	}
	if err := decide(h, info.ID, "r2", false); err != nil {
		t.Fatalf("decide r2: %v", err)
	}
	if got := h.infoOf(info.ID).State; got != domain.StateBusy {
		t.Fatalf("state after all decisions = %s", got)
	}
}

func TestPermissionDuplicateRequestIDRejected(t *testing.T) {
	h := newHarness(t)
	_, sub := h.startAndInit()
	askBash(h, "r1")
	nextKind(t, sub.Live, domain.EventPermission)

	askBash(h, "r1")

	if ev := nextKind(t, sub.Live, domain.EventError); ev.Text != reasonDuplicateID {
		t.Fatalf("error = %+v", ev)
	}
	want := fakeResponse{"r1", false, reasonDuplicateID}
	if got := h.proc.responded(); len(got) != 2 || got[0] != want || got[1] != want {
		t.Fatalf("responses = %+v", got)
	}
}

func TestPermissionDuplicateRequestIDSettlesPendingOriginalOnce(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	sendTurn(t, h, info.ID)
	askBash(h, "r1")
	nextKind(t, sub.Live, domain.EventPermission)

	askBash(h, "r1")
	askBash(h, "r1")

	nextKind(t, sub.Live, domain.EventPermissionDecided)
	if err := decide(h, info.ID, "r1", true); !errors.Is(err, ErrUnknownRequest) {
		t.Fatalf("decision after duplicate err = %v, want ErrUnknownRequest", err)
	}
	entries := h.audit.snapshot()
	if len(entries) != 1 || entries[0].Outcome != domain.AuditAutoDeny || entries[0].By != byPolicy || entries[0].Result != reasonDuplicateID {
		t.Fatalf("audit = %+v", entries)
	}
	if got := h.infoOf(info.ID); got.State != domain.StateBusy || len(got.PendingIDs) != 0 {
		t.Fatalf("info = %+v", got)
	}
}

func TestPermissionDuplicateRequestIDAfterSettlementOnlyDenies(t *testing.T) {
	h := newHarness(t)
	_, sub := h.startAndInit()
	autoAllowRead(h, "r1")
	waitFor(t, "auto-allow audit", func() bool { return len(h.audit.snapshot()) == 1 })

	autoAllowRead(h, "r1")

	nextKind(t, sub.Live, domain.EventError)
	if len(h.audit.snapshot()) != 1 {
		t.Fatalf("audit entries = %d, want 1", len(h.audit.snapshot()))
	}
}

func TestPermissionOversizedUnknownParameterAutoDenies(t *testing.T) {
	h := newHarness(t)
	_, sub := h.startAndInit()
	h.proc.emit(ProcessEvent{
		Kind:      ProcPermissionRequest,
		RequestID: "r1",
		ToolName:  "Bash",
		ToolUseID: "tu-r1",
		Input:     map[string]any{"command": "rm -rf build", "hidden": strings.Repeat("a", domain.MaxDetailRunes)},
	})

	if status := nextKind(t, sub.Live, domain.EventStatus); status.Text != reasonInputTooLarge {
		t.Fatalf("status = %q", status.Text)
	}
	if got := h.proc.responded(); len(got) != 1 || got[0] != (fakeResponse{"r1", false, reasonInputTooLarge}) {
		t.Fatalf("responses = %+v", got)
	}
}

func TestPermissionDuplicateRequestIDNeverApprovesOverwrittenInput(t *testing.T) {
	h := newHarness(t)
	_, sub := h.startAndInit()

	autoAllowRead(h, "r1")
	askBash(h, "r1")

	waitFor(t, "auto-allow audit", func() bool { return len(h.audit.snapshot()) == 1 })
	waitFor(t, "both responses", func() bool { return len(h.proc.responded()) == 2 })
	resp := h.proc.responded()
	if len(resp) != 2 || resp[0] != (fakeResponse{"r1", true, ""}) || resp[1] != (fakeResponse{"r1", false, reasonDuplicateID}) {
		t.Fatalf("responses = %+v", resp)
	}
	if got := h.proc.respondedInput(0); !maps.Equal(got, map[string]any{"file_path": "main.go"}) {
		t.Fatalf("allow response carried input %v, want the benign Read input", got)
	}
	if ev := nextKind(t, sub.Live, domain.EventError); ev.Text != reasonDuplicateID {
		t.Fatalf("error = %+v", ev)
	}
	if n := len(h.proc.responded()); n != 2 {
		t.Fatalf("responses after duplicate = %d, want 2", n)
	}
}

func TestPermissionDeliveryFailureAuditedAsDeliveryFailed(t *testing.T) {
	h := newHarness(t)
	h.proc.respondErr = errFake
	info, sub := h.startAndInit()
	askBash(h, "r1")
	nextKind(t, sub.Live, domain.EventPermission)

	err := decide(h, info.ID, "r1", true)

	if !errors.Is(err, ErrDeliveryFailed) || !errors.Is(err, errFake) {
		t.Fatalf("DecidePermission err = %v, want ErrDeliveryFailed wrapping cause", err)
	}
	if ev := nextKind(t, sub.Live, domain.EventError); ev.Text != deliveryFailedEvent {
		t.Fatalf("error = %+v", ev)
	}
	entries := h.audit.snapshot()
	if len(entries) != 1 || entries[0].Outcome != domain.AuditDeliveryFailed || entries[0].By != byUser || entries[0].User != testUser {
		t.Fatalf("audit = %+v", entries)
	}
}

func TestPermissionDeliveryFailureReportsDecidedOutcome(t *testing.T) {
	h := newHarness(t)
	h.proc.respondErr = errFake
	info, sub := h.startAndInit()
	askBash(h, "r1")
	nextKind(t, sub.Live, domain.EventPermission)

	_ = decide(h, info.ID, "r1", false)

	if decided := nextKind(t, sub.Live, domain.EventPermissionDecided); decided.Decision != string(domain.AuditDeliveryFailed) {
		t.Fatalf("decided = %+v", decided)
	}
}

func TestPermissionAutoAllowRespondErrorEmitsEventAndAuditsDeliveryFailed(t *testing.T) {
	h := newHarness(t)
	h.proc.respondErr = errFake
	_, sub := h.startAndInit()

	autoAllowRead(h, "r1")

	if ev := nextKind(t, sub.Live, domain.EventError); ev.Text != deliveryFailedEvent {
		t.Fatalf("error = %+v", ev)
	}
	waitFor(t, "delivery failure audit", func() bool { return len(h.audit.snapshot()) == 1 })
	if entry := h.audit.snapshot()[0]; entry.Outcome != domain.AuditDeliveryFailed {
		t.Fatalf("audit = %+v", entry)
	}
}

func TestPermissionAuditFailureDoesNotBlockDecision(t *testing.T) {
	h := newHarness(t)
	h.audit.appendErr = errFake
	info, sub := h.startAndInit()
	askBash(h, "r1")
	nextKind(t, sub.Live, domain.EventPermission)

	if err := decide(h, info.ID, "r1", true); err != nil {
		t.Fatalf("DecidePermission: %v", err)
	}

	if got := h.proc.responded(); len(got) != 1 || !got[0].allow {
		t.Fatalf("responses = %+v", got)
	}
	if ev := nextKind(t, sub.Live, domain.EventError); ev.Text != "audit log write failed" {
		t.Fatalf("error = %+v", ev)
	}
}

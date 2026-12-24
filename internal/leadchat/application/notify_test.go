package application

import (
	"sync"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

type recordingNotifier struct {
	mu    sync.Mutex
	calls int
}

func (n *recordingNotifier) LeadsChanged() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.calls++
}

func (n *recordingNotifier) count() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.calls
}

func newNotifyHarness(t *testing.T) (*harness, *recordingNotifier) {
	t.Helper()
	h := newHarness(t)
	n := &recordingNotifier{}
	h.sessions.SetNotifier(n)
	return h, n
}

func (h *harness) startWith(proc *fakeProcess) SessionInfo {
	h.t.Helper()
	h.launcher.mu.Lock()
	h.launcher.proc = proc
	h.launcher.mu.Unlock()
	return h.start()
}

func waitCountAbove(t *testing.T, n *recordingNotifier, before int) {
	t.Helper()
	waitFor(t, "leads changed notification", func() bool { return n.count() > before })
}

func startIdle(t *testing.T, h *harness, n *recordingNotifier) (SessionInfo, Subscription) {
	t.Helper()
	info, sub := h.startAndInit()
	waitFor(t, "start and init notifications", func() bool { return n.count() == 2 })
	return info, sub
}

func TestNotifyFiresWhenSessionStarts(t *testing.T) {
	h, n := newNotifyHarness(t)

	h.start()

	if got := n.count(); got != 1 {
		t.Fatalf("notifications after start = %d, want 1", got)
	}
}

func TestNotifyFiresWhenPermissionPendingWhileOtherSessionIdle(t *testing.T) {
	h, n := newNotifyHarness(t)
	idle, _ := startIdle(t, h, n)
	if got := h.infoOf(idle.ID).State; got != domain.StateIdle {
		t.Fatalf("session A state = %s, want idle", got)
	}
	busyProc := newFakeProcess()
	busy := h.startWith(busyProc)
	busyProc.emit(ProcessEvent{Kind: ProcInit, SessionID: "cli-b"})
	waitFor(t, "session B idle", func() bool { return h.infoOf(busy.ID).State == domain.StateIdle })
	waitFor(t, "session B start and init notifications", func() bool { return n.count() == 4 })
	before := n.count()

	busyProc.emit(ProcessEvent{Kind: ProcPermissionRequest, RequestID: "r1", ToolName: "Bash", ToolUseID: "tu-r1", Input: map[string]any{"command": "rm -rf build"}})

	waitCountAbove(t, n, before)
	if got := h.infoOf(busy.ID).PendingIDs; len(got) != 1 || got[0] != "r1" {
		t.Fatalf("pending = %v, want [r1]", got)
	}
}

func TestNotifyFiresOnUserDecision(t *testing.T) {
	for _, allow := range []bool{true, false} {
		h, n := newNotifyHarness(t)
		info, _ := startIdle(t, h, n)
		beforeAsk := n.count()
		askBash(h, "r1")
		waitCountAbove(t, n, beforeAsk)
		before := n.count()

		if err := decide(h, info.ID, "r1", allow); err != nil {
			t.Fatalf("DecidePermission(allow=%v): %v", allow, err)
		}

		if got := n.count(); got != before+1 {
			t.Fatalf("allow=%v notifications = %d, want %d", allow, got, before+1)
		}
	}
}

func TestNotifyFiresOnApprovalTimeout(t *testing.T) {
	h, n := newNotifyHarness(t)
	h.sessions.approvalTimeout = 20 * time.Millisecond
	info, _ := startIdle(t, h, n)
	beforeAsk := n.count()

	askBash(h, "r1")

	waitCountAbove(t, n, beforeAsk)
	waitFor(t, "timeout settlement", func() bool { return len(h.infoOf(info.ID).PendingIDs) == 0 })
	waitFor(t, "timeout notification", func() bool { return n.count() == beforeAsk+2 })
}

func TestNotifyFiresOnStop(t *testing.T) {
	h, n := newNotifyHarness(t)
	info, _ := startIdle(t, h, n)
	before := n.count()

	if err := (StopLead{Sessions: h.sessions}).Execute(testUser, info.ID); err != nil {
		t.Fatalf("StopLead: %v", err)
	}

	if got := n.count(); got != before+1 {
		t.Fatalf("notifications after stop = %d, want %d", got, before+1)
	}
}

func TestNotifyFiresOnProcessExit(t *testing.T) {
	h, n := newNotifyHarness(t)
	info, _ := startIdle(t, h, n)
	before := n.count()

	h.proc.emit(ProcessEvent{Kind: ProcExited})

	waitCountAbove(t, n, before)
	if got := h.infoOf(info.ID).State; got != domain.StateStopped {
		t.Fatalf("state = %s, want stopped", got)
	}
}

func TestNotifyIgnoresTextDelta(t *testing.T) {
	h, n := newNotifyHarness(t)
	info, sub := startIdle(t, h, n)
	before := n.count()

	h.proc.emit(ProcessEvent{Kind: ProcTextDelta, Text: "partial "})
	h.proc.emit(ProcessEvent{Kind: ProcTextDelta, Text: "words"})
	h.proc.emit(ProcessEvent{Kind: ProcAssistantText, Text: "done"})
	nextKind(t, sub.Live, domain.EventAssistant)

	if got := n.count(); got != before {
		t.Fatalf("notifications after delta = %d, want %d", got, before)
	}
	if got := h.infoOf(info.ID).State; got != domain.StateIdle {
		t.Fatalf("state = %s, want idle", got)
	}
}

func TestNotifyDoesNotRepeatForUnchangedList(t *testing.T) {
	h, n := newNotifyHarness(t)
	startIdle(t, h, n)
	before := n.count()

	h.sessions.notifyListChanged()
	h.sessions.notifyListChanged()
	(ListLeads{Sessions: h.sessions}).Execute(testUser)

	if got := n.count(); got != before {
		t.Fatalf("notifications for unchanged list = %d, want %d", got, before)
	}
}

func TestSessionsWorkWithoutNotifier(t *testing.T) {
	h := newHarness(t)
	info := h.start()

	if got := (ListLeads{Sessions: h.sessions}).Execute(testUser); len(got) != 1 || got[0].ID != info.ID {
		t.Fatalf("list = %+v", got)
	}
	if err := (StopLead{Sessions: h.sessions}).Execute(testUser, info.ID); err != nil {
		t.Fatalf("StopLead: %v", err)
	}
}

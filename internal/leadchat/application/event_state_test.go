package application

import (
	"testing"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

func TestEveryStateChangeReachesTheSubscriber(t *testing.T) {
	h := newHarness(t)
	info := h.start()
	sub := h.subscribe(info.ID, 0)

	h.proc.emit(ProcessEvent{Kind: ProcReady})
	assertState(t, nextKind(t, sub.Live, domain.EventStatus), domain.StateIdle)

	sendTurn(t, h, info.ID)
	assertState(t, nextKind(t, sub.Live, domain.EventUser), domain.StateBusy)

	h.proc.emit(ProcessEvent{Kind: ProcPermissionRequest, RequestID: "req-1", ToolName: "Write", ToolUseID: "tu-1", Input: map[string]any{"file_path": "a.txt", "content": "x"}})
	assertState(t, nextKind(t, sub.Live, domain.EventPermission), domain.StateWaitingApproval)

	if err := (DecidePermission{Sessions: h.sessions}).Execute(testUser, info.ID, "req-1", true); err != nil {
		t.Fatal(err)
	}
	assertState(t, nextKind(t, sub.Live, domain.EventPermissionDecided), domain.StateBusy)

	h.proc.emit(ProcessEvent{Kind: ProcResult})
	assertState(t, nextKind(t, sub.Live, domain.EventStatus), domain.StateIdle)

	if err := (StopLead{Sessions: h.sessions}).Execute(testUser, info.ID); err != nil {
		t.Fatal(err)
	}
	assertState(t, nextKind(t, sub.Live, domain.EventStatus), domain.StateStopped)
}

func assertState(t *testing.T, ev domain.ChatEvent, want domain.SessionState) {
	t.Helper()
	if ev.State != want {
		t.Fatalf("%s event state = %s, want %s", ev.Kind, ev.State, want)
	}
}

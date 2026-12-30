package application

import (
	"testing"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

func TestLeadOwnOutputStartsABusyTurn(t *testing.T) {
	tests := []struct {
		name  string
		event ProcessEvent
	}{
		{name: "text delta", event: ProcessEvent{Kind: ProcTextDelta, Text: "hello"}},
		{name: "assistant text", event: ProcessEvent{Kind: ProcAssistantText, Text: "hello"}},
		{name: "tool use", event: ProcessEvent{Kind: ProcToolUse, ToolName: "Read", ToolUseID: "tu-1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			info, sub := h.startAndInit()

			h.proc.emit(tt.event)
			waitFor(t, "busy state", func() bool { return h.infoOf(info.ID).State == domain.StateBusy })
			h.proc.emit(ProcessEvent{Kind: ProcResult})

			if status := nextKind(t, sub.Live, domain.EventStatus); status.Text != StatusTurnComplete {
				t.Fatalf("status = %q, want turn complete", status.Text)
			}
			if got := h.infoOf(info.ID).State; got != domain.StateIdle {
				t.Fatalf("state after result = %s, want idle", got)
			}
		})
	}
}

func TestLeadOwnOutputNotifiesOncePerStartedTurn(t *testing.T) {
	h, n := newNotifyHarness(t)
	info, sub := startIdle(t, h, n)
	before := n.count()

	for range 5 {
		h.proc.emit(ProcessEvent{Kind: ProcTextDelta, Text: "word "})
	}
	h.proc.emit(ProcessEvent{Kind: ProcAssistantText, Text: "word"})
	h.proc.emit(ProcessEvent{Kind: ProcWarning, Text: "sync"})
	nextKind(t, sub.Live, domain.EventStatus)

	if got := n.count(); got != before+1 {
		t.Fatalf("notifications = %d, want %d", got, before+1)
	}
	if got := h.infoOf(info.ID).State; got != domain.StateBusy {
		t.Fatalf("state = %s, want busy", got)
	}
}

func TestLeadToolResultAndWarningDoNotStartATurn(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()

	h.proc.emit(ProcessEvent{Kind: ProcToolResult, ToolUseID: "tu-unknown", Text: "ok"})
	h.proc.emit(ProcessEvent{Kind: ProcWarning, Text: "sync"})
	nextKind(t, sub.Live, domain.EventStatus)

	if got := h.infoOf(info.ID).State; got != domain.StateIdle {
		t.Fatalf("state = %s, want idle", got)
	}
}

func TestStartLeadTurnOnlyFromAnIdleSession(t *testing.T) {
	tests := []struct {
		name   string
		state  domain.SessionState
		active bool
		want   bool
	}{
		{name: "idle starts", state: domain.StateIdle, want: true},
		{name: "stopped stays stopped", state: domain.StateStopped},
		{name: "starting stays starting", state: domain.StateStarting},
		{name: "turn already active", state: domain.StateIdle, active: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sess := newSession(t.Context(), "s1", testUser, domain.Project{}, testModel, fixedClock())
			sess.state = tt.state
			sess.turnActive = tt.active

			if got := sess.startLeadTurn(); got != tt.want {
				t.Fatalf("startLeadTurn() = %v, want %v", got, tt.want)
			}
			if tt.want && (sess.state != domain.StateBusy || !sess.turnActive) {
				t.Fatalf("state = %s turnActive = %v, want busy and active", sess.state, sess.turnActive)
			}
			if !tt.want && sess.state != tt.state {
				t.Fatalf("state = %s, want %s", sess.state, tt.state)
			}
		})
	}
}

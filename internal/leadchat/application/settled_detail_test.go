package application

import (
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

const settledRequestID = "settle-1"

func settledCommand() string {
	return "echo " + testSecret + " && " + probeEvilPayload
}

func permissionReplayEvent(t *testing.T, h *harness, id string) domain.ChatEvent {
	t.Helper()
	for _, ev := range h.replayLen(id) {
		if ev.Kind == domain.EventPermission {
			return ev
		}
	}
	t.Fatal("no permission event in replay")
	return domain.ChatEvent{}
}

func askSettledCommand(h *harness) {
	askBashCommand(h, settledRequestID, settledCommand())
}

func TestPendingReplayKeepsFullDetail(t *testing.T) {
	h := newHarnessWithRedactor(t, redactTestSecret)
	info, sub := h.startAndInit()
	askSettledCommand(h)
	nextKind(t, sub.Live, domain.EventPermission)

	ev := permissionReplayEvent(t, h, info.ID)

	if ev.Detail != settledCommand() || ev.DetailTruncated {
		t.Fatalf("pending replay detail = %q truncated=%v, want full command", ev.Detail, ev.DetailTruncated)
	}
}

func TestSettledReplayShowsRedactedSummaryOnly(t *testing.T) {
	const longApproval = time.Hour
	tests := []struct {
		name    string
		timeout time.Duration
		settle  func(t *testing.T, h *harness, id string)
	}{
		{"allow", longApproval, func(t *testing.T, h *harness, id string) {
			if err := decide(h, id, settledRequestID, true); err != nil {
				t.Fatalf("allow: %v", err)
			}
		}},
		{"deny", longApproval, func(t *testing.T, h *harness, id string) {
			if err := decide(h, id, settledRequestID, false); err != nil {
				t.Fatalf("deny: %v", err)
			}
		}},
		{"timeout", 20 * time.Millisecond, func(t *testing.T, h *harness, id string) {}},
		{"cancelled", longApproval, func(t *testing.T, h *harness, id string) {
			if err := (StopLead{Sessions: h.sessions}).Execute(testUser, id); err != nil {
				t.Fatalf("stop: %v", err)
			}
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarnessWithRedactor(t, redactTestSecret)
			h.sessions.approvalTimeout = tc.timeout
			info, sub := h.startAndInit()
			askSettledCommand(h)
			nextKind(t, sub.Live, domain.EventPermission)

			tc.settle(t, h, info.ID)
			nextKind(t, sub.Live, domain.EventPermissionDecided)

			ev := permissionReplayEvent(t, h, info.ID)
			if ev.Detail != ev.Summary || ev.Detail == "" || ev.DetailTruncated {
				t.Fatalf("settled replay detail = %q truncated=%v, want summary %q", ev.Detail, ev.DetailTruncated, ev.Summary)
			}
			if strings.Contains(ev.Detail, testSecret) {
				t.Fatalf("settled replay leaked secret: %q", ev.Detail)
			}
		})
	}
}

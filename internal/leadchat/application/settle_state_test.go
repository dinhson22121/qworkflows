package application

import (
	"testing"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

func TestSettleAfterTurnEndLeavesIdle(t *testing.T) {
	h := newHarness(t)
	info, _ := h.startAndInit()
	sendTurn(t, h, info.ID)
	askBash(h, "r1")
	h.proc.emit(ProcessEvent{Kind: ProcResult})
	waitFor(t, StatusTurnComplete, func() bool {
		return countEvents(h.replayLen(info.ID), domain.EventStatus, StatusTurnComplete) == 1
	})
	if got := h.infoOf(info.ID).State; got != domain.StateWaitingApproval {
		t.Fatalf("state after turn end with pending request = %s, want waiting_approval", got)
	}

	if err := decide(h, info.ID, "r1", true); err != nil {
		t.Fatalf("DecidePermission: %v", err)
	}

	if got := h.infoOf(info.ID).State; got != domain.StateIdle {
		t.Fatalf("state after settling post-turn = %s, want idle", got)
	}
}

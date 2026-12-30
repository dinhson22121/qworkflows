package application

import (
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

func TestTextArrivingAfterStopIsNotAddedBelowTheStoppedLine(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	h.proc.emit(ProcessEvent{Kind: ProcTextDelta, Text: strings.Repeat("early words ", 20)})
	nextKind(t, sub.Live, domain.EventAssistantDelta)
	sess, err := h.sessions.lookupOwned(testUser, info.ID)
	if err != nil {
		t.Fatal(err)
	}
	sess.markStopped()

	h.sessions.holdDelta(sess, strings.Repeat("late words ", 20))
	h.sessions.flushHeld(sess)

	replay := sess.subscribe(0).Replay
	last := replay[len(replay)-1]
	if last.Kind != domain.EventStatus || last.Text != string(domain.StateStopped) {
		t.Fatalf("last event = %+v, want the stopped line", last)
	}
}

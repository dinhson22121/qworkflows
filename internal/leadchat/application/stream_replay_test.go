package application

import (
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

const drainTimeout = 2 * time.Second

func (h *harness) sessionOf(id string) *session {
	h.t.Helper()
	sess, err := h.sessions.lookupOwned(testUser, id)
	if err != nil {
		h.t.Fatalf("lookupOwned: %v", err)
	}
	return sess
}

func countKind(events []domain.ChatEvent, kind domain.EventKind, requestID string) int {
	n := 0
	for _, ev := range events {
		if ev.Kind == kind && (requestID == "" || ev.RequestID == requestID) {
			n++
		}
	}
	return n
}

func emitDeltas(sess *session, texts ...string) {
	for _, text := range texts {
		sess.emit(domain.ChatEvent{Kind: domain.EventAssistantDelta, Text: text})
	}
}

func TestDeltasDoNotEvictHistoryOrPendingPermission(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	askBash(h, "r1")
	nextKind(t, sub.Live, domain.EventPermission)

	for range EventHistory + 1 {
		emitDeltas(h.sessionOf(info.ID), "x")
	}

	replay := h.replayLen(info.ID)
	if n := countKind(replay, domain.EventPermission, "r1"); n != 1 {
		t.Fatalf("pending permission in replay %d times, want 1", n)
	}
}

func TestNewSubscriberGetsStreamedTextOnce(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	emitDeltas(h.sessionOf(info.ID), "ab", "cd")
	first := nextKind(t, sub.Live, domain.EventAssistantDelta)

	replay := h.replayLen(info.ID)
	if n := countKind(replay, domain.EventAssistantDelta, ""); n != 1 || replay[len(replay)-1].Text != "abcd" {
		t.Fatalf("fresh replay deltas = %d, want one partial with abcd", n)
	}
	resumed := h.subscribe(info.ID, first.Seq)
	if len(resumed.Replay) != 1 || resumed.Replay[0].Text != "cd" {
		t.Fatalf("resumed replay = %+v, want only the unseen suffix cd", resumed.Replay)
	}
}

func TestPartialTextResetsWhenAssistantMessageLands(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	sess := h.sessionOf(info.ID)
	emitDeltas(sess, "partial")
	nextKind(t, sub.Live, domain.EventAssistantDelta)
	sess.emit(domain.ChatEvent{Kind: domain.EventAssistant, Text: "partial"})

	if n := countKind(h.replayLen(info.ID), domain.EventAssistantDelta, ""); n != 0 {
		t.Fatalf("deltas replayed after the full message = %d, want 0", n)
	}
}

func drainUntilClosed(t *testing.T, ch <-chan domain.ChatEvent) []domain.ChatEvent {
	t.Helper()
	var got []domain.ChatEvent
	deadline := time.After(drainTimeout)
	for {
		select {
		case ev, open := <-ch:
			if !open {
				return got
			}
			got = append(got, ev)
		case <-deadline:
			t.Fatalf("live channel not closed, got %+v", got)
		}
	}
}

func TestStopDeliversEveryPendingDecisionThenEnd(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	askBash(h, "r1")
	askBash(h, "r2")
	nextKind(t, sub.Live, domain.EventPermission)
	nextKind(t, sub.Live, domain.EventPermission)

	if err := (StopLead{Sessions: h.sessions}).Execute(testUser, info.ID); err != nil {
		t.Fatalf("StopLead: %v", err)
	}

	got := drainUntilClosed(t, sub.Live)
	if n := countKind(got, domain.EventPermissionDecided, ""); n != 2 {
		t.Fatalf("permission_decided events = %d, want 2 (%+v)", n, got)
	}
	if last := got[len(got)-1]; last.Kind != domain.EventEnd {
		t.Fatalf("last live event = %s, want end", last.Kind)
	}
}

func TestSubscriberOfFinishedSessionIsToldItIsFinished(t *testing.T) {
	h := newHarness(t)
	info, _ := h.startAndInit()
	askBash(h, "r1")
	if err := (StopLead{Sessions: h.sessions}).Execute(testUser, info.ID); err != nil {
		t.Fatalf("StopLead: %v", err)
	}

	sub := h.subscribe(info.ID, 0)

	if !sub.Finished {
		t.Fatal("subscription to a stopped lead is not marked finished")
	}
	drainUntilClosed(t, sub.Live)
}

func TestIdleLeadSubscriptionStaysOpen(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	fresh := h.subscribe(info.ID, 0)

	h.sessionOf(info.ID).emit(domain.ChatEvent{Kind: domain.EventStatus, Text: "idle"})

	if fresh.Finished {
		t.Fatal("idle lead subscription marked finished")
	}
	nextKind(t, fresh.Live, domain.EventStatus)
	nextKind(t, sub.Live, domain.EventStatus)
}

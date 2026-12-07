package application

import (
	"testing"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

func TestSubscribeReplaysOnlyEventsAfterSeq(t *testing.T) {
	h := newHarness(t)
	info, _ := h.startAndInit()
	h.proc.emit(ProcessEvent{Kind: ProcAssistantText, Text: "a"})
	h.proc.emit(ProcessEvent{Kind: ProcAssistantText, Text: "b"})
	waitFor(t, "two deltas", func() bool { return len(h.replayLen(info.ID)) == 3 })

	sub := h.subscribe(info.ID, 1)

	if len(sub.Replay) != 2 || sub.Replay[0].Seq != 2 || sub.Replay[1].Seq != 3 {
		t.Fatalf("replay = %+v", sub.Replay)
	}
	if sub.Info.ID != info.ID || sub.Info.State != domain.StateIdle {
		t.Fatalf("info = %+v", sub.Info)
	}
}

func TestSubscribeLiveReceivesNewEventsInOrder(t *testing.T) {
	h := newHarness(t)
	info, _ := h.startAndInit()
	sub := h.subscribe(info.ID, 0)

	h.proc.emit(ProcessEvent{Kind: ProcAssistantText, Text: "live"})

	if ev := nextKind(t, sub.Live, domain.EventAssistant); ev.Text != "live" || ev.Seq != int64(len(sub.Replay)+1) {
		t.Fatalf("live event = %+v", ev)
	}
}

func TestSubscribeSlowSubscriberIsDropped(t *testing.T) {
	h := newHarness(t)
	info, _ := h.startAndInit()
	sub := h.subscribe(info.ID, 0)

	for range subscriberBuffer + 10 {
		h.proc.emit(ProcessEvent{Kind: ProcAssistantText, Text: "x"})
	}
	waitFor(t, "all deltas", func() bool { return len(h.replayLen(info.ID)) == 1+subscriberBuffer+10 })

	received := 0
	waitClosed(t, drainCounting(sub.Live, &received))
	if received > subscriberBuffer {
		t.Fatalf("received %d events from dropped subscriber", received)
	}
}

func TestSubscribeCancelIsIdempotent(t *testing.T) {
	h := newHarness(t)
	info, _ := h.startAndInit()
	sub, err := SubscribeLead{Sessions: h.sessions}.Execute(testUser, info.ID, 0)
	if err != nil {
		t.Fatalf("SubscribeLead: %v", err)
	}

	sub.Cancel()
	sub.Cancel()

	waitClosed(t, sub.Live)
}

func TestSubscribeToStoppedSessionGetsClosedChannel(t *testing.T) {
	h := newHarness(t)
	info := h.start()
	if err := (StopLead{Sessions: h.sessions}).Execute(testUser, info.ID); err != nil {
		t.Fatalf("StopLead: %v", err)
	}

	sub := h.subscribe(info.ID, 0)

	waitClosed(t, sub.Live)
	if sub.Info.State != domain.StateStopped || len(sub.Replay) == 0 {
		t.Fatalf("subscription = %+v", sub)
	}
}

func TestSubscribeUnknownSession(t *testing.T) {
	h := newHarness(t)

	if _, err := (SubscribeLead{Sessions: h.sessions}).Execute(testUser, "missing", 0); err == nil {
		t.Fatal("expected ErrNotFound")
	}
}

func drainCounting(live <-chan domain.ChatEvent, counter *int) <-chan domain.ChatEvent {
	done := make(chan domain.ChatEvent)
	go func() {
		defer close(done)
		for range live {
			*counter++
		}
	}()
	return done
}

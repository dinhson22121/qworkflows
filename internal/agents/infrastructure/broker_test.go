package infrastructure

import (
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
)

const (
	receiveTimeout   = 5 * time.Second
	concurrentTotal  = 500
	concurrentWriter = 4
)

func testEvent(index int) application.Event {
	return application.Event{Kind: application.EventMessage, AgentID: fmt.Sprintf("agent-%d", index)}
}

func publishRange(broker *Broker, from, to int) {
	for index := from; index <= to; index++ {
		broker.Publish(testEvent(index))
	}
}

func eventIDs(events []SequencedEvent) []int64 {
	ids := make([]int64, 0, len(events))
	for _, event := range events {
		ids = append(ids, event.ID)
	}
	return ids
}

func receive(t *testing.T, live <-chan SequencedEvent, count int) []SequencedEvent {
	t.Helper()
	got := make([]SequencedEvent, 0, count)
	timeout := time.After(receiveTimeout)
	for len(got) < count {
		select {
		case event, ok := <-live:
			if !ok {
				t.Fatalf("live channel closed after %d of %d events", len(got), count)
			}
			got = append(got, event)
		case <-timeout:
			t.Fatalf("timed out after %d of %d events", len(got), count)
		}
	}
	return got
}

func assertClosed(t *testing.T, live <-chan SequencedEvent) {
	t.Helper()
	select {
	case _, ok := <-live:
		if ok {
			t.Fatal("live channel delivered an event, want closed")
		}
	case <-time.After(receiveTimeout):
		t.Fatal("live channel not closed before deadline")
	}
}

func TestPublishDeliversInOrderWithMonotonicIDs(t *testing.T) {
	broker := NewBroker(10, 10)
	_, live, cancel := broker.Subscribe(0)
	defer cancel()

	publishRange(broker, 1, 3)
	got := receive(t, live, 3)

	if want := []int64{1, 2, 3}; !slices.Equal(eventIDs(got), want) {
		t.Fatalf("IDs = %v, want %v", eventIDs(got), want)
	}
	for index, event := range got {
		if want := fmt.Sprintf("agent-%d", index+1); event.AgentID != want {
			t.Fatalf("event %d AgentID = %q, want %q", index, event.AgentID, want)
		}
	}
}

func TestSubscribeReplaysRetainedEventsAfterLastID(t *testing.T) {
	tests := []struct {
		name      string
		published int
		history   int
		lastID    int64
		want      []int64
	}{
		{name: "replays events after last id", published: 5, history: 10, lastID: 2, want: []int64{3, 4, 5}},
		{name: "zero replays every retained event", published: 5, history: 10, lastID: 0, want: []int64{1, 2, 3, 4, 5}},
		{name: "last id older than retention returns retained events", published: 5, history: 3, lastID: 0, want: []int64{3, 4, 5}},
		{name: "last id at head replays nothing", published: 5, history: 10, lastID: 5, want: nil},
		{name: "last id beyond head replays nothing", published: 5, history: 10, lastID: 9, want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			broker := NewBroker(tt.history, 10)
			publishRange(broker, 1, tt.published)

			replay, live, cancel := broker.Subscribe(tt.lastID)
			defer cancel()

			if !slices.Equal(eventIDs(replay), tt.want) {
				t.Fatalf("replay IDs = %v, want %v", eventIDs(replay), tt.want)
			}
			publishRange(broker, tt.published+1, tt.published+1)
			next := receive(t, live, 1)
			if next[0].ID != int64(tt.published+1) {
				t.Fatalf("live ID = %d, want %d", next[0].ID, tt.published+1)
			}
		})
	}
}

func TestNewBrokerFallsBackToDefaults(t *testing.T) {
	tests := []struct {
		name   string
		size   int
		buffer int
	}{
		{name: "zero values", size: 0, buffer: 0},
		{name: "negative values", size: -1, buffer: -5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			broker := NewBroker(tt.size, tt.buffer)
			publishRange(broker, 1, defaultHistorySize+1)

			replay, live, cancel := broker.Subscribe(0)
			defer cancel()

			if len(replay) != defaultHistorySize {
				t.Fatalf("replay len = %d, want %d", len(replay), defaultHistorySize)
			}
			if replay[0].ID != 2 {
				t.Fatalf("replay first ID = %d, want 2", replay[0].ID)
			}
			if cap(live) != defaultSubscriberBuffer {
				t.Fatalf("buffer = %d, want %d", cap(live), defaultSubscriberBuffer)
			}
		})
	}
}

func TestSlowSubscriberIsDroppedWhileFastSubscriberKeepsReceiving(t *testing.T) {
	broker := NewBroker(10, 2)
	_, slow, slowCancel := broker.Subscribe(0)
	_, fast, fastCancel := broker.Subscribe(0)
	defer fastCancel()

	publishRange(broker, 1, 2)
	receive(t, fast, 2)
	publishRange(broker, 3, 3)

	buffered := receive(t, slow, 2)
	if want := []int64{1, 2}; !slices.Equal(eventIDs(buffered), want) {
		t.Fatalf("slow buffered IDs = %v, want %v", eventIDs(buffered), want)
	}
	assertClosed(t, slow)
	slowCancel()

	if got := receive(t, fast, 1); got[0].ID != 3 {
		t.Fatalf("fast ID = %d, want 3", got[0].ID)
	}
	publishRange(broker, 4, 4)
	if got := receive(t, fast, 1); got[0].ID != 4 {
		t.Fatalf("fast ID = %d, want 4", got[0].ID)
	}
}

func TestCancelIsIdempotentAndClosesLive(t *testing.T) {
	broker := NewBroker(10, 10)
	_, live, cancel := broker.Subscribe(0)

	cancel()
	cancel()
	assertClosed(t, live)
	publishRange(broker, 1, 1)
}

func TestConcurrentPublishHasNoGapsOrDuplicates(t *testing.T) {
	broker := NewBroker(concurrentTotal, concurrentTotal)
	perWriter := concurrentTotal / concurrentWriter

	var writers sync.WaitGroup
	for writer := range concurrentWriter {
		writers.Add(1)
		go func() {
			defer writers.Done()
			publishRange(broker, writer*perWriter+1, (writer+1)*perWriter)
		}()
	}
	replay, live, cancel := broker.Subscribe(0)
	defer cancel()
	seen := receive(t, live, concurrentTotal-len(replay))
	writers.Wait()

	combined := append(eventIDs(replay), eventIDs(seen)...)
	for index, id := range combined {
		if id != int64(index+1) {
			t.Fatalf("position %d has ID %d, want %d (gap or duplicate)", index, id, index+1)
		}
	}
}

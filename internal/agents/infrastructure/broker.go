package infrastructure

import (
	"slices"
	"sort"
	"sync"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
)

const (
	defaultHistorySize      = 1000
	defaultSubscriberBuffer = 64
)

var _ application.EventPublisher = (*Broker)(nil)

type SequencedEvent = application.SequencedEvent

type Broker struct {
	mu               sync.Mutex
	historySize      int
	subscriberBuffer int
	lastID           int64
	history          []SequencedEvent
	subscribers      map[chan SequencedEvent]struct{}
}

func NewBroker(historySize, subscriberBuffer int) *Broker {
	return &Broker{
		historySize:      positiveOr(historySize, defaultHistorySize),
		subscriberBuffer: positiveOr(subscriberBuffer, defaultSubscriberBuffer),
		subscribers:      map[chan SequencedEvent]struct{}{},
	}
}

func positiveOr(value, fallback int) int {
	if value > 0 {
		return value
	}
	return fallback
}

func (b *Broker) Publish(event application.Event) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lastID++
	sequenced := SequencedEvent{ID: b.lastID, Event: event}
	b.remember(sequenced)
	for live := range b.subscribers {
		select {
		case live <- sequenced:
		default:
			b.closeSubscriber(live)
		}
	}
}

func (b *Broker) remember(event SequencedEvent) {
	b.history = append(b.history, event)
	if excess := len(b.history) - b.historySize; excess > 0 {
		b.history = b.history[excess:]
	}
}

func (b *Broker) Subscribe(lastEventID int64) ([]SequencedEvent, <-chan SequencedEvent, func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	replay := b.eventsAfter(lastEventID)
	live := make(chan SequencedEvent, b.subscriberBuffer)
	b.subscribers[live] = struct{}{}
	return replay, live, func() { b.unsubscribe(live) }
}

func (b *Broker) eventsAfter(lastEventID int64) []SequencedEvent {
	if lastEventID < 0 {
		return nil
	}
	start := sort.Search(len(b.history), func(i int) bool {
		return b.history[i].ID > lastEventID
	})
	return slices.Clone(b.history[start:])
}

func (b *Broker) unsubscribe(live chan SequencedEvent) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.subscribers[live]; ok {
		b.closeSubscriber(live)
	}
}

func (b *Broker) closeSubscriber(live chan SequencedEvent) {
	close(live)
	delete(b.subscribers, live)
}

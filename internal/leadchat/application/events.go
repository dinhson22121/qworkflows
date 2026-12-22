package application

import (
	"slices"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

const subscriberBuffer = 256

type subscriber struct {
	ch chan domain.ChatEvent
}

func (sess *session) emit(ev domain.ChatEvent) {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	sess.emitLocked(ev)
}

func (sess *session) emitLocked(ev domain.ChatEvent) {
	sess.seq++
	ev.Seq = sess.seq
	ev.At = sess.clock()
	ev.State = sess.state
	sess.events = appendCapped(sess.events, ev)
	for sub := range sess.subs {
		select {
		case sub.ch <- ev:
		default:
			close(sub.ch)
			delete(sess.subs, sub)
		}
	}
}

func appendCapped(events []domain.ChatEvent, ev domain.ChatEvent) []domain.ChatEvent {
	if len(events) == EventHistory {
		events = events[1:]
	}
	return append(events, ev)
}

func (sess *session) subscribe(afterSeq int64) Subscription {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	sub := &subscriber{ch: make(chan domain.ChatEvent, subscriberBuffer)}
	if sess.state == domain.StateStopped {
		close(sub.ch)
	} else {
		sess.subs[sub] = struct{}{}
	}
	return Subscription{
		Info:   sess.infoLocked(),
		Replay: replayAfter(sess.events, afterSeq),
		Live:   sub.ch,
		Cancel: func() { sess.unsubscribe(sub) },
	}
}

func (sess *session) unsubscribe(sub *subscriber) {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if _, ok := sess.subs[sub]; ok {
		delete(sess.subs, sub)
		close(sub.ch)
	}
}

func replayAfter(events []domain.ChatEvent, afterSeq int64) []domain.ChatEvent {
	index := slices.IndexFunc(events, func(ev domain.ChatEvent) bool { return ev.Seq > afterSeq })
	if index < 0 {
		return nil
	}
	return slices.Clone(events[index:])
}

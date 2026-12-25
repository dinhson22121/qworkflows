package application

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

const subscriberBuffer = 256

type subscriber struct {
	ch chan domain.ChatEvent
}

type deltaMark struct {
	seq int64
	end int
}

type partialStream struct {
	text  strings.Builder
	marks []deltaMark
}

func (p *partialStream) add(seq int64, text string) {
	p.text.WriteString(text)
	p.marks = append(p.marks, deltaMark{seq: seq, end: p.text.Len()})
}

func (p *partialStream) reset() {
	p.text.Reset()
	p.marks = nil
}

func (p *partialStream) after(afterSeq int64) (domain.ChatEvent, bool) {
	index := slices.IndexFunc(p.marks, func(m deltaMark) bool { return m.seq > afterSeq })
	if index < 0 {
		return domain.ChatEvent{}, false
	}
	start := 0
	if index > 0 {
		start = p.marks[index-1].end
	}
	return domain.ChatEvent{
		Seq:  p.marks[len(p.marks)-1].seq,
		Kind: domain.EventAssistantDelta,
		Text: p.text.String()[start:],
	}, true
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
	sess.record(ev)
	for sub := range sess.subs {
		select {
		case sub.ch <- ev:
		default:
			close(sub.ch)
			delete(sess.subs, sub)
		}
	}
}

func (sess *session) record(ev domain.ChatEvent) {
	switch ev.Kind {
	case domain.EventAssistantDelta:
		sess.partial.add(ev.Seq, ev.Text)
		return
	case domain.EventAssistant, domain.EventUser:
		sess.partial.reset()
	}
	sess.keep(ev)
}

func (sess *session) keep(ev domain.ChatEvent) {
	if len(sess.events) == EventHistory {
		sess.evictedThrough = sess.events[0].Seq
		sess.events = sess.events[1:]
	}
	sess.events = append(sess.events, ev)
}

func (sess *session) subscribe(afterSeq int64) Subscription {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	sub := &subscriber{ch: make(chan domain.ChatEvent, subscriberBuffer)}
	finished := sess.state == domain.StateStopped
	if finished {
		close(sub.ch)
	} else {
		sess.subs[sub] = struct{}{}
	}
	return Subscription{
		Info:     sess.infoLocked(),
		Replay:   sess.replayLocked(afterSeq),
		Missed:   sess.evictedThrough > afterSeq,
		Live:     sub.ch,
		Finished: finished,
		Cancel:   func() { sess.unsubscribe(sub) },
	}
}

func (sess *session) replayLocked(afterSeq int64) []domain.ChatEvent {
	replay := replayAfter(sess.events, afterSeq)
	replay = append(replay, sess.pendingPermissionsLocked(replay, afterSeq)...)
	if partial, ok := sess.partial.after(afterSeq); ok {
		partial.State = sess.state
		replay = append(replay, partial)
	}
	slices.SortStableFunc(replay, func(a, b domain.ChatEvent) int { return cmp.Compare(a.Seq, b.Seq) })
	return replay
}

func (sess *session) pendingPermissionsLocked(replay []domain.ChatEvent, afterSeq int64) []domain.ChatEvent {
	var missing []domain.ChatEvent
	for _, id := range slices.Sorted(maps.Keys(sess.pending)) {
		req := sess.pending[id]
		if req.seq <= afterSeq || hasPermissionEvent(replay, id) {
			continue
		}
		missing = append(missing, req.permissionEvent(sess.state))
	}
	return missing
}

func hasPermissionEvent(events []domain.ChatEvent, requestID string) bool {
	return slices.ContainsFunc(events, func(ev domain.ChatEvent) bool {
		return ev.Kind == domain.EventPermission && ev.RequestID == requestID
	})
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

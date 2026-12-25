package application

import (
	"context"
	"slices"
	"sync"
	"time"
)

const (
	ViewerTTL        = 90 * time.Second
	failureWindow    = 10 * time.Minute
	repeatedFailures = 3
	maxPendingEvents = 20
)

type Watcher struct {
	notice  *Notice
	source  SignalSource
	mu      sync.Mutex
	viewers map[string]*viewer
}

type viewer struct {
	seenAt   time.Time
	lang     string
	primed   bool
	known    map[string]bool
	failures map[string][]time.Time
	pending  []pendingEvent
}

type pendingEvent struct {
	key   string
	event Event
}

func NewWatcher(notice *Notice, source SignalSource) *Watcher {
	return &Watcher{notice: notice, source: source, viewers: map[string]*viewer{}}
}

func (w *Watcher) Seen(user, lang string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	v := w.viewers[user]
	if v == nil {
		v = &viewer{known: map[string]bool{}, failures: map[string][]time.Time{}}
		w.viewers[user] = v
	}
	v.seenAt, v.lang = w.notice.harness.clock.Now(), lang
}

func (w *Watcher) open() map[string]*viewer {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.notice.harness.clock.Now()
	open := map[string]*viewer{}
	for user, v := range w.viewers {
		if now.Sub(v.seenAt) > ViewerTTL {
			delete(w.viewers, user)
			continue
		}
		open[user] = v
	}
	return open
}

func (w *Watcher) Tick(ctx context.Context) {
	for user, v := range w.open() {
		v.observe(w.source.Signals(ctx, user), w.notice.harness.clock.Now())
		if len(v.pending) == 0 {
			continue
		}
		w.mu.Lock()
		lang := v.lang
		w.mu.Unlock()
		out := w.notice.Execute(ctx, NoticeInput{User: user, Lang: lang, Events: v.events()})
		if !out.Suppressed {
			v.pending = nil
		}
	}
}

func (v *viewer) events() []Event {
	events := make([]Event, len(v.pending))
	for i, p := range v.pending {
		events[i] = p.event
	}
	return events
}

func (v *viewer) observe(signals []Signal, now time.Time) {
	present := map[string]bool{}
	for _, s := range signals {
		present[s.Key] = true
		if s.Kind == EventRepeatedFailure {
			v.countFailure(s, now)
			continue
		}
		if v.known[s.Key] {
			continue
		}
		v.known[s.Key] = true
		if v.primed || s.Kind == EventWaiting {
			v.queue(s, now)
		}
	}
	v.primed = true
	for key := range v.known {
		if !present[key] {
			delete(v.known, key)
		}
	}
	v.pending = slices.DeleteFunc(v.pending, func(p pendingEvent) bool {
		return p.event.Kind == EventWaiting && !present[p.key]
	})
}

func (v *viewer) countFailure(s Signal, now time.Time) {
	seen := slices.DeleteFunc(v.failures[s.Key], func(at time.Time) bool { return now.Sub(at) > failureWindow })
	if !slices.ContainsFunc(seen, s.At.Equal) && now.Sub(s.At) <= failureWindow {
		seen = append(seen, s.At)
	}
	if len(seen) >= repeatedFailures {
		v.queue(s, now)
		seen = nil
	}
	v.failures[s.Key] = seen
}

func (v *viewer) queue(s Signal, now time.Time) {
	v.pending = append(v.pending, pendingEvent{key: s.Key, event: Event{Kind: s.Kind, Subject: s.Subject, Detail: s.Detail, At: now}})
	v.pending = v.pending[max(len(v.pending)-maxPendingEvents, 0):]
}

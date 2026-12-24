package api

import "sync"

const maxStreamsPerUser = 32

type streamLimiter struct {
	mu     sync.Mutex
	counts map[string]int
}

func newStreamLimiter() *streamLimiter {
	return &streamLimiter{counts: map[string]int{}}
}

func (l *streamLimiter) acquire(owner string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.counts[owner] >= maxStreamsPerUser {
		return false
	}
	l.counts[owner]++
	return true
}

func (l *streamLimiter) release(owner string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.counts[owner] <= 1 {
		delete(l.counts, owner)
		return
	}
	l.counts[owner]--
}

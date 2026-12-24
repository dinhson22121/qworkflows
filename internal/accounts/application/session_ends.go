package application

import (
	"context"
	"sync"
	"time"

	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
)

type SessionEnds struct {
	recheck time.Duration
	mu      sync.Mutex
	next    uint64
	scopes  map[string]map[uint64]context.CancelFunc
}

func NewSessionEnds(recheck time.Duration) *SessionEnds {
	return &SessionEnds{recheck: recheck, scopes: map[string]map[uint64]context.CancelFunc{}}
}

func (e *SessionEnds) Scope(parent context.Context, session domain.Session, allowed func() bool) context.Context {
	ctx, cancel := context.WithDeadline(parent, session.ExpiresAt)
	key := e.add(session.ID, cancel)
	context.AfterFunc(ctx, func() { e.remove(session.ID, key) })
	go e.watchAllowlist(ctx, cancel, allowed)
	return ctx
}

func (e *SessionEnds) End(sessionID string) {
	e.mu.Lock()
	cancels := e.scopes[sessionID]
	delete(e.scopes, sessionID)
	e.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
}

func (e *SessionEnds) tracked() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	total := 0
	for _, scopes := range e.scopes {
		total += len(scopes)
	}
	return total
}

func (e *SessionEnds) add(sessionID string, cancel context.CancelFunc) uint64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.next++
	if e.scopes[sessionID] == nil {
		e.scopes[sessionID] = map[uint64]context.CancelFunc{}
	}
	e.scopes[sessionID][e.next] = cancel
	return e.next
}

func (e *SessionEnds) remove(sessionID string, key uint64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	scopes := e.scopes[sessionID]
	delete(scopes, key)
	if len(scopes) == 0 {
		delete(e.scopes, sessionID)
	}
}

func (e *SessionEnds) watchAllowlist(ctx context.Context, cancel context.CancelFunc, allowed func() bool) {
	ticker := time.NewTicker(e.recheck)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if !allowed() {
				cancel()
				return
			}
		}
	}
}

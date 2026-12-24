package application

import (
	"context"
	"sync"

	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
)

type SessionEnds struct {
	mu     sync.Mutex
	next   uint64
	scopes map[string]map[uint64]context.CancelFunc
}

func NewSessionEnds() *SessionEnds {
	return &SessionEnds{scopes: map[string]map[uint64]context.CancelFunc{}}
}

func (e *SessionEnds) Scope(parent context.Context, session domain.Session) (context.Context, func()) {
	ctx, cancel := context.WithDeadline(parent, session.ExpiresAt)
	key := e.add(session.ID, cancel)
	return ctx, func() {
		cancel()
		e.remove(session.ID, key)
	}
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

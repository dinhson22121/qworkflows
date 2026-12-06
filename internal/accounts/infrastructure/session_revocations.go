package infrastructure

import (
	"sync"
	"time"

	"github.com/dinhson22121/qworkflows/internal/accounts/application"
)

var _ application.SessionRevocations = (*MemorySessionRevocations)(nil)

type MemorySessionRevocations struct {
	mu      sync.Mutex
	clock   application.Clock
	entries map[string]time.Time
}

func NewMemorySessionRevocations(clock application.Clock) *MemorySessionRevocations {
	return &MemorySessionRevocations{clock: clock, entries: map[string]time.Time{}}
}

func (m *MemorySessionRevocations) Revoke(sessionID string, expiresAt time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.clock()
	m.pruneLocked(now)
	if now.Before(expiresAt) {
		m.entries[sessionID] = expiresAt
	}
}

func (m *MemorySessionRevocations) IsRevoked(sessionID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pruneLocked(m.clock())
	_, revoked := m.entries[sessionID]
	return revoked
}

func (m *MemorySessionRevocations) pruneLocked(now time.Time) {
	for id, expiresAt := range m.entries {
		if !now.Before(expiresAt) {
			delete(m.entries, id)
		}
	}
}

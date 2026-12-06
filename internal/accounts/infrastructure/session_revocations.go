package infrastructure

import (
	"sync"
	"time"

	"github.com/dinhson22121/qworkflows/internal/accounts/application"
)

const pruneInterval = time.Minute

var _ application.SessionRevocations = (*FileSessionRevocations)(nil)

type FileSessionRevocations struct {
	mu        sync.RWMutex
	clock     application.Clock
	path      string
	entries   map[string]time.Time
	lastPrune time.Time
}

func NewFileSessionRevocations(path string, clock application.Clock) (*FileSessionRevocations, error) {
	entries, err := loadRevocations(path, clock())
	if err != nil {
		return nil, err
	}
	if err := compactRevocations(path, entries); err != nil {
		return nil, err
	}
	return &FileSessionRevocations{clock: clock, path: path, entries: entries}, nil
}

func (s *FileSessionRevocations) Revoke(sessionID string, expiresAt time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock()
	s.pruneLocked(now)
	if !now.Before(expiresAt) {
		return nil
	}
	if _, revoked := s.entries[sessionID]; revoked {
		return nil
	}
	if err := appendRevocation(s.path, revocationRecord{ID: sessionID, ExpiresAt: expiresAt}); err != nil {
		return err
	}
	s.entries[sessionID] = expiresAt
	return nil
}

func (s *FileSessionRevocations) IsRevoked(sessionID string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	expiresAt, revoked := s.entries[sessionID]
	return revoked && s.clock().Before(expiresAt), nil
}

func (s *FileSessionRevocations) pruneLocked(now time.Time) {
	if now.Sub(s.lastPrune) < pruneInterval {
		return
	}
	s.lastPrune = now
	for id, expiresAt := range s.entries {
		if !now.Before(expiresAt) {
			delete(s.entries, id)
		}
	}
}

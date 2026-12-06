package application

import "sync"

type Store struct {
	mu       sync.RWMutex
	snapshot Snapshot
}

func (s *Store) Get() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.snapshot.clone()
}

func (s *Store) set(snapshot Snapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.snapshot = snapshot.clone()
}

func (s *Store) markDisconnected() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.snapshot.Connected = false
}

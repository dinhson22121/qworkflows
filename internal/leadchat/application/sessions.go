package application

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

type Redactor func(string) string

type IDGenerator func() string

type Sessions struct {
	root            context.Context
	launcher        Launcher
	catalog         domain.Catalog
	audit           AuditLog
	redact          Redactor
	newID           IDGenerator
	clock           Clock
	approvalTimeout time.Duration

	mu       sync.Mutex
	byID     map[string]*session
	creation []*session
}

func NewSessions(root context.Context, launcher Launcher, catalog domain.Catalog, audit AuditLog, redact Redactor, newID IDGenerator, clock Clock) *Sessions {
	if clock == nil {
		clock = time.Now
	}
	return &Sessions{
		root:            root,
		launcher:        launcher,
		catalog:         catalog,
		audit:           audit,
		redact:          redact,
		newID:           newID,
		clock:           clock,
		approvalTimeout: ApprovalTimeout,
		byID:            map[string]*session{},
	}
}

func (s *Sessions) StopAll() {
	for _, sess := range s.snapshot() {
		s.stopSession(sess, actorSystem, bySystem)
	}
}

func (s *Sessions) redacted(text string) string {
	if s.redact == nil {
		return text
	}
	return s.redact(text)
}

func (s *Sessions) lookup(id string) (*session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.byID[id]
	if !ok {
		return nil, ErrNotFound
	}
	return sess, nil
}

func (s *Sessions) reserve(sess *session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeCountLocked() >= MaxSessions {
		return ErrTooManySessions
	}
	s.byID[sess.id] = sess
	s.creation = append(s.creation, sess)
	return nil
}

func (s *Sessions) release(sess *session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.byID, sess.id)
	s.creation = slices.DeleteFunc(s.creation, func(other *session) bool { return other == sess })
}

func (s *Sessions) snapshot() []*session {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.creation)
}

func (s *Sessions) activeCountLocked() int {
	active := 0
	for _, sess := range s.creation {
		if !sess.isStopped() {
			active++
		}
	}
	return active
}

func (s *Sessions) stopSession(sess *session, actor, by string) bool {
	proc, claimed, ok := sess.markStopped()
	if !ok {
		return false
	}
	if proc != nil {
		if err := proc.Close(); err != nil {
			sess.emit(domain.ChatEvent{Kind: domain.EventError, Text: "failed to close lead process"})
		}
	}
	sess.cancel()
	for _, req := range claimed {
		s.appendAudit(sess, s.entry(sess, req, actor, domain.AuditCancelled, by))
	}
	return true
}

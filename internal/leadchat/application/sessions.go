package application

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

type Redactor func(string) string

type CommandLine interface {
	Redact(text string) string
	Open(text string) (start int, unfinished bool)
	After(released string) CommandLine
}

type IDGenerator func() string

type Sessions struct {
	root            context.Context
	launcher        Launcher
	catalog         domain.Catalog
	audit           AuditLog
	redact          Redactor
	line            CommandLine
	newID           IDGenerator
	clock           Clock
	approvalTimeout time.Duration
	notifier        LeadChangeNotifier

	mu            sync.Mutex
	byID          map[string]*session
	creation      []*session
	notifyMu      sync.Mutex
	listSignature string
}

func NewSessions(root context.Context, launcher Launcher, catalog domain.Catalog, audit AuditLog, redact Redactor, line CommandLine, newID IDGenerator, clock Clock) *Sessions {
	if clock == nil {
		clock = time.Now
	}
	return &Sessions{
		root:            root,
		launcher:        launcher,
		catalog:         catalog,
		audit:           audit,
		redact:          redact,
		line:            line,
		newID:           newID,
		clock:           clock,
		approvalTimeout: ApprovalTimeout,
		byID:            map[string]*session{},
	}
}

func (s *Sessions) SetNotifier(n LeadChangeNotifier) {
	s.notifier = n
}

func (s *Sessions) notifyListChanged() {
	if s.notifier == nil {
		return
	}
	s.notifyMu.Lock()
	sig := s.listSig()
	changed := sig != s.listSignature
	s.listSignature = sig
	s.notifyMu.Unlock()
	if changed {
		s.notifier.LeadsChanged()
	}
}

func (s *Sessions) listSig() string {
	s.mu.Lock()
	list := slices.Clone(s.creation)
	s.mu.Unlock()
	var b strings.Builder
	for _, sess := range list {
		b.WriteString(sess.signature())
		b.WriteByte(0)
	}
	return b.String()
}

func (s *Sessions) StopAll() {
	var group sync.WaitGroup
	for _, sess := range s.snapshot() {
		group.Add(1)
		go func() {
			defer group.Done()
			s.stopSession(sess, bySystem)
		}()
	}
	group.Wait()
}

func (s *Sessions) ManagedCLISessionIDs() map[string]bool {
	ids := map[string]bool{}
	for _, sess := range s.snapshot() {
		if id := sess.info().CLISessionID; id != "" {
			ids[id] = true
		}
	}
	return ids
}

func (s *Sessions) StoppedCLISessionIDs() map[string]time.Time {
	stopped := map[string]time.Time{}
	for _, sess := range s.snapshot() {
		info := sess.info()
		if info.State == domain.StateStopped && info.CLISessionID != "" {
			stopped[info.CLISessionID] = sess.stoppedTime()
		}
	}
	return stopped
}

func (s *Sessions) redacted(text string) string {
	if s.redact == nil {
		return text
	}
	return s.redact(text)
}

func (s *Sessions) lookup(id string) (*session, error) {
	s.mu.Lock()
	evicted := s.evictStoppedLocked()
	sess, ok := s.byID[id]
	s.mu.Unlock()
	if evicted {
		s.notifyListChanged()
	}
	if !ok {
		return nil, ErrNotFound
	}
	return sess, nil
}

func (s *Sessions) lookupOwned(user, id string) (*session, error) {
	sess, err := s.lookup(id)
	if err != nil {
		return nil, err
	}
	if !sess.isOwnedBy(user) {
		return nil, ErrNotFound
	}
	return sess, nil
}

func (s *Sessions) reserve(sess *session) error {
	s.mu.Lock()
	evicted := s.evictStoppedLocked()
	if s.activeCountLocked() >= MaxSessions {
		s.mu.Unlock()
		if evicted {
			s.notifyListChanged()
		}
		return ErrTooManySessions
	}
	s.byID[sess.id] = sess
	s.creation = append(s.creation, sess)
	s.mu.Unlock()
	if evicted {
		s.notifyListChanged()
	}
	return nil
}

func (s *Sessions) release(sess *session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dropLocked(sess)
}

func (s *Sessions) dropLocked(sess *session) {
	delete(s.byID, sess.id)
	s.creation = slices.DeleteFunc(s.creation, func(other *session) bool { return other == sess })
}

func (s *Sessions) snapshot() []*session {
	s.mu.Lock()
	evicted := s.evictStoppedLocked()
	list := slices.Clone(s.creation)
	s.mu.Unlock()
	if evicted {
		s.notifyListChanged()
	}
	return list
}

func (s *Sessions) evictStoppedLocked() bool {
	stopped := s.stoppedOldestFirstLocked()
	expired := countExpired(stopped, s.clock())
	excess := max(len(stopped)-expired-MaxStoppedSessions, 0)
	evict := stopped[:expired+excess]
	for _, sess := range evict {
		s.dropLocked(sess)
	}
	return len(evict) > 0
}

func (s *Sessions) stoppedOldestFirstLocked() []*session {
	var stopped []*session
	for _, sess := range s.creation {
		if sess.isStopped() {
			stopped = append(stopped, sess)
		}
	}
	slices.SortStableFunc(stopped, func(a, b *session) int {
		return a.stoppedTime().Compare(b.stoppedTime())
	})
	return stopped
}

func countExpired(stoppedOldestFirst []*session, now time.Time) int {
	expired := 0
	for expired < len(stoppedOldestFirst) && now.Sub(stoppedOldestFirst[expired].stoppedTime()) >= StoppedTTL {
		expired++
	}
	return expired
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

func (s *Sessions) stopSession(sess *session, by string) bool {
	s.flushHeld(sess)
	proc, claimed, ok := sess.markStopped()
	if !ok {
		return false
	}
	s.notifyListChanged()
	if proc != nil {
		if err := proc.Close(); err != nil {
			sess.emit(domain.ChatEvent{Kind: domain.EventError, Text: "failed to close lead process"})
		}
	}
	sess.cancel()
	s.recordOrphanApprovals(sess)
	for _, req := range claimed {
		s.appendAudit(sess, s.entry(sess, req, sess.owner, domain.AuditCancelled, by))
	}
	return true
}

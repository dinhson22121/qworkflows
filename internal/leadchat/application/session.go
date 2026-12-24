package application

import (
	"context"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

const (
	bySystem = "system"
	byUser   = "user"
	byPolicy = "policy"
)

func normaliseUser(user string) string {
	return strings.ToLower(user)
}

func sameUser(user, owner string) bool {
	return user != "" && user == owner
}

type session struct {
	id          string
	owner       string
	projectName string
	dir         string
	model       string
	startedAt   time.Time
	clock       Clock
	ctx         context.Context
	cancel      context.CancelFunc

	sendMu           sync.Mutex
	mu               sync.Mutex
	proc             Process
	cliSessionID     string
	state            domain.SessionState
	turnActive       bool
	stoppedAt        time.Time
	seq              int64
	held             string
	openPem          string
	line             CommandLine
	forcedAttemptLen int
	events           []domain.ChatEvent
	evictedThrough   int64
	partial          partialStream
	title            string
	pending          map[string]*permissionRequest
	seenRequests     map[string]struct{}
	approvals        map[string]domain.AuditEntry
	subs             map[*subscriber]struct{}
}

func newSession(root context.Context, id, owner string, project domain.Project, model string, clock Clock) *session {
	ctx, cancel := context.WithCancel(root)
	return &session{
		id:           id,
		owner:        owner,
		projectName:  project.Name,
		dir:          project.Dir,
		model:        model,
		startedAt:    clock(),
		clock:        clock,
		ctx:          ctx,
		cancel:       cancel,
		state:        domain.StateStarting,
		pending:      map[string]*permissionRequest{},
		seenRequests: map[string]struct{}{},
		approvals:    map[string]domain.AuditEntry{},
		subs:         map[*subscriber]struct{}{},
	}
}

func (sess *session) info() SessionInfo {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	return sess.infoLocked()
}

func (sess *session) infoLocked() SessionInfo {
	return SessionInfo{
		ID:           sess.id,
		Project:      sess.projectName,
		Model:        sess.model,
		Dir:          sess.dir,
		CLISessionID: sess.cliSessionID,
		State:        sess.state,
		StartedAt:    sess.startedAt,
		Title:        sess.title,
		PendingIDs:   slices.Sorted(maps.Keys(sess.pending)),
	}
}

func (sess *session) signature() string {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	return sess.id + "\x01" + string(sess.state) + "\x01" + sess.title + "\x01" + strings.Join(slices.Sorted(maps.Keys(sess.pending)), "\x02")
}

func (sess *session) isOwnedBy(user string) bool {
	return sameUser(user, sess.owner)
}

func (sess *session) stoppedTime() time.Time {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	return sess.stoppedAt
}

func (sess *session) isStopped() bool {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	return sess.state == domain.StateStopped
}

func (sess *session) process() Process {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	return sess.proc
}

func (sess *session) attach(proc Process) bool {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if sess.state == domain.StateStopped {
		return false
	}
	sess.proc = proc
	return true
}

func (sess *session) markStopped() (Process, []*permissionRequest, bool) {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if sess.state == domain.StateStopped {
		return nil, nil, false
	}
	sess.state = domain.StateStopped
	sess.stoppedAt = sess.clock()
	claimed := sess.claimAllLocked()
	for _, req := range claimed {
		sess.emitLocked(domain.ChatEvent{Kind: domain.EventPermissionDecided, RequestID: req.id, Decision: string(domain.AuditCancelled)})
	}
	sess.emitLocked(domain.ChatEvent{Kind: domain.EventStatus, Text: string(domain.StateStopped)})
	sess.endSubscribersLocked()
	return sess.proc, claimed, true
}

func (sess *session) endSubscribersLocked() {
	for sub := range sess.subs {
		select {
		case sub.ch <- domain.ChatEvent{Kind: domain.EventEnd}:
		default:
		}
	}
	sess.closeSubscribersLocked()
}

func (sess *session) closeSubscribersLocked() {
	for sub := range sess.subs {
		close(sub.ch)
	}
	clear(sess.subs)
}

func (sess *session) claimAllLocked() []*permissionRequest {
	claimed := make([]*permissionRequest, 0, len(sess.pending))
	for id, req := range sess.pending {
		close(req.resolved)
		claimed = append(claimed, req)
		delete(sess.pending, id)
		sess.redactSettledDetailLocked(id)
	}
	return claimed
}

func (sess *session) markRequestSeen(id string) bool {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if _, dup := sess.seenRequests[id]; dup {
		return true
	}
	sess.seenRequests[id] = struct{}{}
	return false
}

func (sess *session) pendingQuestion(id string) (*permissionRequest, bool) {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	req, ok := sess.pending[id]
	return req, ok && len(req.questions) > 0
}

func (sess *session) claimPending(id string) (*permissionRequest, bool) {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	req, ok := sess.pending[id]
	if !ok {
		return nil, false
	}
	delete(sess.pending, id)
	close(req.resolved)
	sess.redactSettledDetailLocked(id)
	return req, true
}

func (sess *session) redactSettledDetailLocked(requestID string) {
	index := slices.IndexFunc(sess.events, func(ev domain.ChatEvent) bool {
		return ev.Kind == domain.EventPermission && ev.RequestID == requestID
	})
	if index < 0 {
		return
	}
	settled := sess.events[index]
	settled.Detail = settled.Summary
	settled.DetailTruncated = false
	sess.events[index] = settled
}

func (sess *session) rememberApproval(toolUseID string, entry domain.AuditEntry) {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	sess.approvals[toolUseID] = entry
}

func (sess *session) takeApproval(toolUseID string) (domain.AuditEntry, bool) {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	entry, ok := sess.approvals[toolUseID]
	if ok {
		delete(sess.approvals, toolUseID)
	}
	return entry, ok
}

func (sess *session) takeApprovals() []domain.AuditEntry {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	ids := slices.Sorted(maps.Keys(sess.approvals))
	entries := make([]domain.AuditEntry, 0, len(ids))
	for _, id := range ids {
		entries = append(entries, sess.approvals[id])
	}
	clear(sess.approvals)
	return entries
}

func (sess *session) settleStateLocked() {
	switch {
	case sess.turnActive:
		updateStateLocked(sess, domain.StateBusy)
	case sess.state == domain.StateWaitingApproval:
		updateStateLocked(sess, domain.StateIdle)
	}
}

func updateStateLocked(sess *session, base domain.SessionState) {
	switch {
	case sess.state == domain.StateStopped:
		return
	case len(sess.pending) > 0:
		sess.state = domain.StateWaitingApproval
	default:
		sess.state = base
	}
}

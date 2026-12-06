package application

import (
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

const (
	reasonApprovalTimeout = "approval timed out"
	reasonDeniedByUser    = "denied by user"
	reasonDuplicateID     = "duplicate permission request id"
	reasonInputTooLarge   = "input too large to review"
)

type permissionRequest struct {
	id              string
	toolName        string
	toolUseID       string
	summary         string
	detail          string
	detailTruncated bool
	detailRedacted  bool
	resolved        chan struct{}
}

type decision struct {
	allow   bool
	message string
	outcome domain.AuditOutcome
	user    string
	by      string
	result  string
}

func (s *Sessions) handlePermissionRequest(sess *session, ev ProcessEvent) {
	req := toolRequest(ev)
	pending := permissionRequest{
		id:        ev.RequestID,
		toolName:  ev.ToolName,
		toolUseID: ev.ToolUseID,
		summary:   s.redacted(domain.Summarize(req)),
		resolved:  make(chan struct{}),
	}
	verdict := domain.Classify(req, sess.dir)
	switch verdict.Decision {
	case domain.DecisionAllow:
		s.settle(sess, &pending, decision{allow: true, outcome: domain.AuditAutoAllow, user: sess.owner, by: byPolicy})
	case domain.DecisionDeny:
		s.autoDeny(sess, &pending, verdict.Reason)
	default:
		s.reviewOrAsk(sess, req, &pending)
	}
}

func (s *Sessions) reviewOrAsk(sess *session, req domain.ToolRequest, pending *permissionRequest) {
	s.withDetail(req, pending)
	if pending.detailTruncated {
		s.autoDeny(sess, pending, reasonInputTooLarge)
		return
	}
	s.askUser(sess, pending)
}

func (s *Sessions) autoDeny(sess *session, pending *permissionRequest, reason string) {
	s.settle(sess, pending, decision{message: reason, result: reason, outcome: domain.AuditAutoDeny, user: sess.owner, by: byPolicy})
	sess.emit(domain.ChatEvent{Kind: domain.EventStatus, Text: reason})
}

func (s *Sessions) withDetail(req domain.ToolRequest, pending *permissionRequest) {
	text, changed := s.detailRedacted(domain.Describe(req))
	pending.detail, pending.detailTruncated = domain.FitDetail(text)
	pending.detailRedacted = changed
}

func (s *Sessions) askUser(sess *session, req *permissionRequest) {
	sess.mu.Lock()
	if sess.state == domain.StateStopped {
		sess.mu.Unlock()
		return
	}
	if _, dup := sess.pending[req.id]; dup {
		sess.mu.Unlock()
		s.respondDuplicate(sess, req)
		return
	}
	sess.pending[req.id] = req
	sess.emitLocked(domain.ChatEvent{
		Kind:            domain.EventPermission,
		RequestID:       req.id,
		ToolName:        req.toolName,
		ToolUseID:       req.toolUseID,
		Summary:         req.summary,
		Detail:          req.detail,
		DetailTruncated: req.detailTruncated,
		DetailRedacted:  req.detailRedacted,
	})
	updateStateLocked(sess, domain.StateBusy)
	sess.mu.Unlock()
	go s.awaitDecision(sess, req)
}

func (s *Sessions) respondDuplicate(sess *session, req *permissionRequest) {
	s.respond(sess, req.id, false, reasonDuplicateID)
	sess.emit(domain.ChatEvent{Kind: domain.EventError, Text: reasonDuplicateID})
}

func (s *Sessions) awaitDecision(sess *session, req *permissionRequest) {
	timer := time.NewTimer(s.approvalTimeout)
	defer timer.Stop()
	select {
	case <-req.resolved:
	case <-sess.ctx.Done():
	case <-timer.C:
		if _, claimed := sess.claimPending(req.id); claimed {
			s.settlePending(sess, req, decision{message: reasonApprovalTimeout, outcome: domain.AuditTimeout, user: sess.owner, by: bySystem})
		}
	}
}

func (s *Sessions) decidePending(sess *session, req *permissionRequest, allow bool, user string) {
	d := decision{allow: allow, outcome: domain.AuditAllow, user: user, by: byUser}
	if !allow {
		d = decision{message: reasonDeniedByUser, outcome: domain.AuditDeny, user: user, by: byUser}
	}
	s.settlePending(sess, req, d)
}

func (s *Sessions) settlePending(sess *session, req *permissionRequest, d decision) {
	s.settle(sess, req, d)
	sess.mu.Lock()
	defer sess.mu.Unlock()
	sess.emitLocked(domain.ChatEvent{Kind: domain.EventPermissionDecided, RequestID: req.id, Decision: string(d.outcome)})
	updateStateLocked(sess, domain.StateBusy)
}

func (s *Sessions) settle(sess *session, req *permissionRequest, d decision) {
	entry := s.entry(sess, req, d.user, d.outcome, d.by)
	entry.Result = d.result
	if d.allow && req.toolUseID != "" {
		sess.rememberApproval(req.toolUseID, entry)
	}
	s.respond(sess, req.id, d.allow, d.message)
	s.appendAudit(sess, entry)
}

func (s *Sessions) respond(sess *session, requestID string, allow bool, message string) {
	if err := sess.process().Respond(requestID, allow, message); err != nil {
		sess.emit(domain.ChatEvent{Kind: domain.EventError, Text: "failed to deliver permission decision"})
	}
}

func (s *Sessions) entry(sess *session, req *permissionRequest, user string, outcome domain.AuditOutcome, by string) domain.AuditEntry {
	return domain.AuditEntry{
		User:      user,
		SessionID: sess.id,
		Project:   sess.projectName,
		RequestID: req.id,
		Tool:      req.toolName,
		Summary:   req.summary,
		Outcome:   outcome,
		By:        by,
	}
}

func (s *Sessions) appendAudit(sess *session, entry domain.AuditEntry) {
	entry.At = s.clock()
	if err := s.audit.Append(entry); err != nil {
		sess.emit(domain.ChatEvent{Kind: domain.EventError, Text: "audit log write failed"})
	}
}

package application

import (
	"fmt"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

const (
	reasonApprovalTimeout                      = "approval timed out"
	reasonDeniedByUser                         = "denied by user"
	reasonDuplicateID                          = "duplicate permission request id"
	reasonQuestionSkipped                      = "The user did not answer the question."
	reasonQuestionTimeout                      = "The time to answer the question ran out."
	DisplayQuestionTimeout domain.AuditOutcome = "question_timeout"
	reasonInputTooLarge                        = "input too large to review"
	deliveryFailedEvent                        = "failed to deliver permission decision"
)

type permissionRequest struct {
	id              string
	toolName        string
	toolUseID       string
	summary         string
	detail          string
	detailTruncated bool
	input           map[string]any
	questions       []domain.Question
	shown           []domain.Question
	seq             int64
	resolved        chan struct{}
}

func (req *permissionRequest) reviewDetail() string {
	if len(req.questions) > 0 {
		return ""
	}
	return req.detail
}

func (req *permissionRequest) permissionEvent(state domain.SessionState) domain.ChatEvent {
	return domain.ChatEvent{
		Seq:             req.seq,
		Kind:            domain.EventPermission,
		RequestID:       req.id,
		ToolName:        req.toolName,
		ToolUseID:       req.toolUseID,
		Summary:         req.summary,
		Detail:          req.reviewDetail(),
		DetailTruncated: req.detailTruncated,
		Questions:       req.shown,
		State:           state,
	}
}

type decision struct {
	allow   bool
	message string
	outcome domain.AuditOutcome
	user    string
	by      string
	result  string
	display domain.AuditOutcome
}

func (s *Sessions) handlePermissionRequest(sess *session, ev ProcessEvent) {
	if sess.markRequestSeen(ev.RequestID) {
		s.respondDuplicate(sess, ev.RequestID)
		return
	}
	req := toolRequest(ev)
	questions := s.questionsOf(ev)
	pending := permissionRequest{
		id:        ev.RequestID,
		toolName:  ev.ToolName,
		toolUseID: ev.ToolUseID,
		summary:   s.summaryOf(req, questions),
		input:     ev.Input,
		questions: questions,
		shown:     s.displayQuestions(questions),
		resolved:  make(chan struct{}),
	}
	verdict := domain.Classify(req, sess.dir)
	switch verdict.Decision {
	case domain.DecisionAllow:
		_ = s.settle(sess, &pending, decision{allow: true, outcome: domain.AuditAutoAllow, user: sess.owner, by: byPolicy})
	case domain.DecisionDeny:
		s.autoDeny(sess, &pending, verdict.Reason)
	default:
		s.reviewOrAsk(sess, req, &pending)
	}
}

func (s *Sessions) questionsOf(ev ProcessEvent) []domain.Question {
	if ev.ToolName != domain.QuestionTool {
		return nil
	}
	questions, ok := domain.ParseQuestions(ev.Input)
	if !ok {
		return nil
	}
	return questions
}

func (s *Sessions) summaryOf(req domain.ToolRequest, questions []domain.Question) string {
	if len(questions) == 0 {
		return domain.SummarizeRedacted(req, s.redacted)
	}
	return domain.SummarizeTextRedacted(questions[0].Text, s.redacted)
}

func (s *Sessions) displayQuestions(questions []domain.Question) []domain.Question {
	shown := domain.EscapedQuestions(questions)
	for i, question := range shown {
		shown[i].Text = s.redacted(question.Text)
		shown[i].Header = s.redacted(question.Header)
		for j, option := range question.Options {
			shown[i].Options[j] = domain.QuestionOption{Label: s.redacted(option.Label), Description: s.redacted(option.Description)}
		}
	}
	return shown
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
	_ = s.settle(sess, pending, decision{message: reason, result: reason, outcome: domain.AuditAutoDeny, user: sess.owner, by: byPolicy})
	sess.emit(domain.ChatEvent{Kind: domain.EventStatus, Text: reason})
}

func (s *Sessions) withDetail(req domain.ToolRequest, pending *permissionRequest) {
	pending.detail, pending.detailTruncated = domain.FitDetail(domain.Describe(req))
}

func (s *Sessions) askUser(sess *session, req *permissionRequest) {
	sess.mu.Lock()
	if sess.state == domain.StateStopped {
		sess.mu.Unlock()
		return
	}
	sess.pending[req.id] = req
	updateStateLocked(sess, domain.StateBusy)
	sess.emitLocked(req.permissionEvent(sess.state))
	req.seq = sess.seq
	sess.mu.Unlock()
	s.notifyListChanged()
	go s.awaitDecision(sess, req)
}

func (s *Sessions) respondDuplicate(sess *session, requestID string) {
	if original, claimed := sess.claimPending(requestID); claimed {
		_ = s.settlePending(sess, original, decision{message: reasonDuplicateID, result: reasonDuplicateID, outcome: domain.AuditAutoDeny, user: sess.owner, by: byPolicy})
	}
	_ = s.respond(sess, &permissionRequest{id: requestID}, false, reasonDuplicateID)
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
			_ = s.settlePending(sess, req, timeoutDecision(req, sess.owner))
		}
	}
}

func (s *Sessions) decidePending(sess *session, req *permissionRequest, allow bool, user string) error {
	d := decision{allow: allow, outcome: domain.AuditAllow, user: user, by: byUser}
	if !allow {
		d = decision{message: reasonDeniedByUser, outcome: domain.AuditDeny, user: user, by: byUser}
		if len(req.questions) > 0 {
			d = decision{message: reasonQuestionSkipped, outcome: domain.AuditSkipped, user: user, by: byUser}
		}
	}
	return s.settlePending(sess, req, d)
}

func timeoutDecision(req *permissionRequest, owner string) decision {
	if len(req.questions) > 0 {
		return decision{message: reasonQuestionTimeout, outcome: domain.AuditTimeout, display: DisplayQuestionTimeout, user: owner, by: bySystem}
	}
	return decision{message: reasonApprovalTimeout, outcome: domain.AuditTimeout, user: owner, by: bySystem}
}

func (s *Sessions) settlePending(sess *session, req *permissionRequest, d decision) error {
	defer s.notifyListChanged()
	err := s.settle(sess, req, d)
	sess.mu.Lock()
	defer sess.mu.Unlock()
	sess.settleStateLocked()
	sess.emitLocked(domain.ChatEvent{Kind: domain.EventPermissionDecided, RequestID: req.id, Decision: string(settledOutcome(d, err))})
	return err
}

func settledOutcome(d decision, err error) domain.AuditOutcome {
	switch {
	case err != nil:
		return domain.AuditDeliveryFailed
	case d.display != "":
		return d.display
	}
	return d.outcome
}

func (s *Sessions) settle(sess *session, req *permissionRequest, d decision) error {
	entry := s.entry(sess, req, d.user, d.outcome, d.by)
	entry.Result = d.result
	if d.allow && req.toolUseID != "" {
		sess.rememberApproval(req.toolUseID, entry)
	}
	if err := s.respond(sess, req, d.allow, d.message); err != nil {
		sess.takeApproval(req.toolUseID)
		entry.Outcome = domain.AuditDeliveryFailed
		s.appendAudit(sess, entry)
		sess.emit(domain.ChatEvent{Kind: domain.EventError, Text: deliveryFailedEvent})
		return fmt.Errorf("%w: %w", ErrDeliveryFailed, err)
	}
	s.appendAudit(sess, entry)
	return nil
}

func (s *Sessions) respond(sess *session, req *permissionRequest, allow bool, message string) error {
	proc := sess.process()
	if proc == nil {
		return ErrLeadNotReady
	}
	return proc.Respond(req.id, allow, message, req.input)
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

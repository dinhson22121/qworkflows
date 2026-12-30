package application

import (
	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

const (
	toolResultRunes = 2000
	resultOK        = "ok"
	resultError     = "error"
	resultNoResult  = "no result"
)

func (s *Sessions) pump(sess *session, events <-chan ProcessEvent) {
	for {
		select {
		case <-sess.ctx.Done():
			return
		case ev, open := <-events:
			if !open || ev.Kind == ProcExited {
				s.stopSession(sess, bySystem)
				return
			}
			s.handle(sess, ev)
		}
	}
}

func (s *Sessions) handle(sess *session, ev ProcessEvent) {
	if ev.FromSubagent {
		s.handleSubagent(sess, ev)
		return
	}
	if startsLeadTurn(ev.Kind) && sess.startLeadTurn() {
		s.notifyListChanged()
	}
	if ev.Kind != ProcTextDelta {
		s.flushHeld(sess)
	}
	switch ev.Kind {
	case ProcReady:
		if sess.becomeReady("") {
			s.notifyListChanged()
		}
	case ProcInit:
		if sess.becomeReady(ev.SessionID) {
			s.notifyListChanged()
		}
	case ProcTextDelta:
		s.holdDelta(sess, ev.Text)
	case ProcAssistantText:
		sess.emit(domain.ChatEvent{Kind: domain.EventAssistant, Text: s.redacted(ev.Text)})
	case ProcToolUse:
		sess.emit(domain.ChatEvent{Kind: domain.EventTool, ToolName: ev.ToolName, ToolUseID: ev.ToolUseID, Summary: domain.SummarizeRedacted(toolRequest(ev), s.redacted)})
	case ProcToolResult:
		s.handleToolResult(sess, ev)
	case ProcPermissionRequest:
		s.handlePermissionRequest(sess, ev)
	case ProcResult:
		s.recordOrphanApprovals(sess)
		if sess.handleTurnEnd() {
			s.notifyListChanged()
		}
	case ProcError:
		sess.emit(domain.ChatEvent{Kind: domain.EventError, Text: s.redacted(ev.Text)})
	case ProcWarning:
		sess.emit(domain.ChatEvent{Kind: domain.EventStatus, Text: s.redacted(ev.Text)})
	}
}

func (s *Sessions) handleSubagent(sess *session, ev ProcessEvent) {
	if ev.Kind == ProcToolResult {
		s.settleApproval(sess, ev)
	}
}

func (sess *session) becomeReady(cliSessionID string) bool {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if cliSessionID != "" {
		sess.cliSessionID = cliSessionID
	}
	if sess.state != domain.StateStarting {
		return false
	}
	updateStateLocked(sess, domain.StateIdle)
	sess.emitLocked(domain.ChatEvent{Kind: domain.EventStatus, Text: StatusReady})
	return true
}

func (s *Sessions) handleToolResult(sess *session, ev ProcessEvent) {
	sess.emit(domain.ChatEvent{
		Kind:      domain.EventToolResult,
		ToolUseID: ev.ToolUseID,
		Text:      domain.Truncate(s.redacted(ev.Text), toolResultRunes),
		IsError:   ev.IsError,
	})
	s.settleApproval(sess, ev)
}

func (s *Sessions) settleApproval(sess *session, ev ProcessEvent) {
	entry, approved := sess.takeApproval(ev.ToolUseID)
	if !approved {
		return
	}
	entry.Result = resultOK
	if ev.IsError {
		entry.Result = resultError
	}
	s.appendAudit(sess, entry)
}

func startsLeadTurn(kind ProcessEventKind) bool {
	return kind == ProcTextDelta || kind == ProcAssistantText || kind == ProcToolUse
}

func (sess *session) startLeadTurn() bool {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if sess.state != domain.StateIdle || sess.turnActive {
		return false
	}
	sess.turnActive = true
	updateStateLocked(sess, domain.StateBusy)
	return true
}

func (sess *session) handleTurnEnd() bool {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if !sess.turnActive {
		return false
	}
	sess.turnActive = false
	updateStateLocked(sess, domain.StateIdle)
	sess.emitLocked(domain.ChatEvent{Kind: domain.EventStatus, Text: StatusTurnComplete})
	return true
}

func (s *Sessions) recordOrphanApprovals(sess *session) {
	for _, entry := range sess.takeApprovals() {
		entry.Result = resultNoResult
		s.appendAudit(sess, entry)
	}
}

func toolRequest(ev ProcessEvent) domain.ToolRequest {
	return domain.ToolRequest{ToolName: ev.ToolName, Input: ev.Input, ToolUseID: ev.ToolUseID}
}

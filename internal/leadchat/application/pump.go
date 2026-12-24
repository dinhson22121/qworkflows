package application

import (
	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

const (
	toolResultRunes = 2000
	resultOK        = "ok"
	resultError     = "error"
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
			if ev.Kind != ProcTextDelta {
				s.notifyListChanged()
			}
		}
	}
}

func (s *Sessions) handle(sess *session, ev ProcessEvent) {
	if ev.Kind != ProcTextDelta {
		s.flushHeld(sess)
	}
	switch ev.Kind {
	case ProcReady:
		sess.becomeReady("")
	case ProcInit:
		sess.becomeReady(ev.SessionID)
	case ProcTextDelta:
		s.holdDelta(sess, ev.Text)
	case ProcAssistantText:
		sess.emit(domain.ChatEvent{Kind: domain.EventAssistant, Text: s.redacted(ev.Text)})
	case ProcToolUse:
		sess.emit(domain.ChatEvent{Kind: domain.EventTool, ToolName: ev.ToolName, ToolUseID: ev.ToolUseID, Summary: s.redacted(domain.Summarize(toolRequest(ev)))})
	case ProcToolResult:
		s.handleToolResult(sess, ev)
	case ProcPermissionRequest:
		s.handlePermissionRequest(sess, ev)
	case ProcResult:
		sess.handleTurnEnd()
	case ProcError:
		sess.emit(domain.ChatEvent{Kind: domain.EventError, Text: s.redacted(ev.Text)})
	case ProcWarning:
		sess.emit(domain.ChatEvent{Kind: domain.EventStatus, Text: s.redacted(ev.Text)})
	}
}

func (sess *session) becomeReady(cliSessionID string) {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if cliSessionID != "" {
		sess.cliSessionID = cliSessionID
	}
	if sess.state != domain.StateStarting {
		return
	}
	updateStateLocked(sess, domain.StateIdle)
	sess.emitLocked(domain.ChatEvent{Kind: domain.EventStatus, Text: StatusReady})
}

func (s *Sessions) handleToolResult(sess *session, ev ProcessEvent) {
	sess.emit(domain.ChatEvent{
		Kind:      domain.EventToolResult,
		ToolUseID: ev.ToolUseID,
		Text:      domain.Truncate(s.redacted(ev.Text), toolResultRunes),
		IsError:   ev.IsError,
	})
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

func (sess *session) handleTurnEnd() {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if !sess.turnActive {
		return
	}
	sess.turnActive = false
	updateStateLocked(sess, domain.StateIdle)
	sess.emitLocked(domain.ChatEvent{Kind: domain.EventStatus, Text: StatusTurnComplete})
}

func toolRequest(ev ProcessEvent) domain.ToolRequest {
	return domain.ToolRequest{ToolName: ev.ToolName, Input: ev.Input, ToolUseID: ev.ToolUseID}
}

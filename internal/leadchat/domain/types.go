package domain

import "time"

type Decision string

const (
	DecisionAllow Decision = "allow"
	DecisionAsk   Decision = "ask"
	DecisionDeny  Decision = "deny"
)

type ToolRequest struct {
	ToolName  string
	Input     map[string]any
	ToolUseID string
}

type Verdict struct {
	Decision Decision
	Reason   string
}

type EventKind string

const (
	EventUser              EventKind = "user"
	EventAssistantDelta    EventKind = "assistant_delta"
	EventAssistant         EventKind = "assistant"
	EventTool              EventKind = "tool"
	EventToolResult        EventKind = "tool_result"
	EventPermission        EventKind = "permission"
	EventPermissionDecided EventKind = "permission_decided"
	EventStatus            EventKind = "status"
	EventError             EventKind = "error"
	EventEnd               EventKind = "end"
)

type ChatEvent struct {
	Seq             int64
	Kind            EventKind
	Text            string
	ToolName        string
	ToolUseID       string
	RequestID       string
	Summary         string
	Detail          string
	DetailTruncated bool
	Questions       []Question
	Decision        string
	IsError         bool
	State           SessionState
	At              time.Time
}

type AuditOutcome string

const (
	AuditAllow          AuditOutcome = "allow"
	AuditDeny           AuditOutcome = "deny"
	AuditAutoAllow      AuditOutcome = "auto_allow"
	AuditAutoDeny       AuditOutcome = "auto_deny"
	AuditTimeout        AuditOutcome = "timeout"
	AuditCancelled      AuditOutcome = "cancelled"
	AuditDeliveryFailed AuditOutcome = "delivery_failed"
	AuditAnswered       AuditOutcome = "answered"
	AuditSkipped        AuditOutcome = "skipped"
)

type AuditEntry struct {
	At        time.Time
	User      string
	SessionID string
	Project   string
	RequestID string
	Tool      string
	Summary   string
	Outcome   AuditOutcome
	By        string
	Result    string
}

type Project struct {
	Name string
	Dir  string
}

type SessionState string

const (
	StateStarting        SessionState = "starting"
	StateIdle            SessionState = "idle"
	StateBusy            SessionState = "busy"
	StateWaitingApproval SessionState = "waiting_approval"
	StateStopped         SessionState = "stopped"
)

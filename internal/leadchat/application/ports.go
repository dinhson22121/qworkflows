package application

import (
	"context"
	"errors"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

type ProcessEventKind string

const (
	ProcReady             ProcessEventKind = "ready"
	ProcInit              ProcessEventKind = "init"
	ProcTextDelta         ProcessEventKind = "text_delta"
	ProcAssistantText     ProcessEventKind = "assistant_text"
	ProcToolUse           ProcessEventKind = "tool_use"
	ProcToolResult        ProcessEventKind = "tool_result"
	ProcPermissionRequest ProcessEventKind = "permission_request"
	ProcResult            ProcessEventKind = "result"
	ProcError             ProcessEventKind = "error"
	ProcWarning           ProcessEventKind = "warning"
	ProcExited            ProcessEventKind = "exited"
)

const (
	CodeLineTooLarge        = "line_too_large"
	CodeLineTooLargeSkipped = "line_too_large_skipped"
	StatusReady             = "ready"
	StatusTurnComplete      = "turn_complete"
)

type ProcessEvent struct {
	Kind         ProcessEventKind
	Text         string
	ToolName     string
	ToolUseID    string
	RequestID    string
	Input        map[string]any
	IsError      bool
	SessionID    string
	FromSubagent bool
}

type StartSpec struct {
	Dir   string
	Model string
}

type Process interface {
	Send(text string) error
	Respond(requestID string, allow bool, message string, input map[string]any) error
	Events() <-chan ProcessEvent
	Close() error
}

type Launcher interface {
	Start(ctx context.Context, spec StartSpec) (Process, error)
}

type AuditLog interface {
	Append(entry domain.AuditEntry) error
	Recent(limit int) ([]domain.AuditEntry, error)
	RecentFor(user string, limit int) ([]domain.AuditEntry, bool, error)
}

type Clock func() time.Time

type LeadChangeNotifier interface {
	LeadsChanged()
}

var (
	ErrNotFound            = errors.New("lead session not found")
	ErrInvalidProject      = errors.New("project is not in the allowlist")
	ErrInvalidModel        = errors.New("model is not allowed")
	ErrEmptyText           = errors.New("message is empty")
	ErrTextTooLong         = errors.New("message is too long")
	ErrSessionStopped      = errors.New("lead session is stopped")
	ErrUnknownRequest      = errors.New("no pending permission request with that id")
	ErrInvalidAnswers      = errors.New("answers do not match the questions")
	ErrInvalidDecision     = errors.New("a question cannot be allowed, only answered or skipped")
	ErrTooManySessions     = errors.New("too many active lead sessions")
	ErrUserRequired        = errors.New("user is required")
	ErrLeadNotReady        = errors.New("lead process is not ready")
	ErrDeliveryFailed      = errors.New("permission decision could not be delivered to lead process")
	ErrLeadBusy            = errors.New("lead is busy with another turn")
	ErrUnsupportedPlatform = errors.New("lead chat is not supported on this platform")
)

const (
	MaxMessageRunes    = 8000
	MaxSessions        = 5
	EventHistory       = 1000
	ApprovalTimeout    = 10 * time.Minute
	StoppedTTL         = 30 * time.Minute
	MaxStoppedSessions = 20
)

type SessionInfo struct {
	ID           string
	Title        string
	Project      string
	Model        string
	Dir          string
	CLISessionID string
	State        domain.SessionState
	StartedAt    time.Time
	PendingIDs   []string
}

type Subscription struct {
	Info     SessionInfo
	Replay   []domain.ChatEvent
	Live     <-chan domain.ChatEvent
	Finished bool
	Missed   bool
	Cancel   func()
}

var AllowedModels = []string{"opus", "sonnet", "haiku"}

package application

import (
	"context"
	"encoding/json"
	"time"

	"github.com/dinhson22121/qworkflows/internal/companion/domain"
)

type ToolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type ToolCall struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type ModelRequest struct {
	SystemPrompt string        `json:"system_prompt"`
	Messages     []domain.Turn `json:"messages"`
	Tools        []ToolDef     `json:"tools"`
	Meter        string        `json:"meter"`
}

type ModelResponse struct {
	Text      string       `json:"text"`
	ToolCalls []ToolCall   `json:"tool_calls,omitempty"`
	Usage     domain.Usage `json:"usage"`
}

type Model interface {
	Complete(ctx context.Context, req ModelRequest) (ModelResponse, error)
}

type Observatory interface {
	Agents(ctx context.Context) (string, error)
	History(ctx context.Context, query string) (string, error)
	Cost(ctx context.Context) (string, error)
}

type NotesStore interface {
	Load(ctx context.Context) (domain.Notes, error)
	Save(ctx context.Context, notes domain.Notes) error
}

type Redactor interface {
	Redact(text string) string
}

type LedgerStore interface {
	Load(ctx context.Context) (domain.LedgerState, error)
	Save(ctx context.Context, state domain.LedgerState) error
}

type AuditSink interface {
	Turn(user, kind string, meter domain.Meter)
}

type SignalSource interface {
	Signals(ctx context.Context, user string) []Signal
}

type Signal struct {
	Kind    EventKind
	Key     string
	Subject string
	Detail  string
	At      time.Time
}

type userKey struct{}

func WithUser(ctx context.Context, user string) context.Context {
	return context.WithValue(ctx, userKey{}, user)
}

func UserFrom(ctx context.Context) string {
	user, _ := ctx.Value(userKey{}).(string)
	return user
}

type Clock interface {
	Now() time.Time
}

type SystemClock struct{}

func (SystemClock) Now() time.Time {
	return time.Now()
}

type FallbackReason string

const (
	FallbackNone     FallbackReason = ""
	FallbackBudget   FallbackReason = "budget"
	FallbackError    FallbackReason = "error"
	FallbackTimeout  FallbackReason = "timeout"
	FallbackMaxSteps FallbackReason = "max_steps"
)

type Phrases func(lang string, reason FallbackReason) string

type EventKind string

const (
	EventWaiting         EventKind = "waiting"
	EventFinished        EventKind = "finished"
	EventRepeatedFailure EventKind = "repeated_failure"
)

func (k EventKind) Valid() bool {
	switch k {
	case EventWaiting, EventFinished, EventRepeatedFailure:
		return true
	default:
		return false
	}
}

type Event struct {
	Kind    EventKind
	Subject string
	Detail  string
	At      time.Time
}

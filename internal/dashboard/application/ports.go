package application

import (
	"context"
	"errors"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

type AgentLister interface {
	Execute(now time.Time) []agentsapp.Summary
}

type CIState string

const (
	CIUnknown CIState = "unknown"
	CIPassing CIState = "passing"
	CIFailing CIState = "failing"
	CIPending CIState = "pending"
	CISkipped CIState = "skipped"
)

type BranchStatus struct {
	Worktree     bool
	WorktreePath string
	PRNumber     int
	Merged       bool
	CI           CIState
}

type BranchInspector interface {
	Inspect(ctx context.Context, cwd, branch string) BranchStatus
	CurrentBranch(ctx context.Context, cwd string) string
}

type LimitsReader interface {
	Load() (domain.UsageLimits, error)
}

// ErrCorruptLimits marks saved limits that can be replaced, unlike a failed read.
var ErrCorruptLimits = errors.New("saved usage limits are corrupt")

var ErrLimitsBusy = errors.New("usage limits are locked by another process")

type LimitsStore interface {
	LimitsReader
	Save(limits domain.UsageLimits) error
	Update(merge func(saved domain.UsageLimits) domain.UsageLimits) error
}

const (
	SourceKindClaude  = "claude"
	SourceKindAgy     = "agy"
	SourceKindSandbox = "sandbox"
)

type DataSource struct {
	Name         string
	Kind         string
	Path         string
	Available    bool
	LastActivity time.Time
}

type SourceInspector interface {
	Sources() []DataSource
}

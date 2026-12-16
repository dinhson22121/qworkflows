package application

import (
	"context"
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
}

type LimitsReader interface {
	Load() (domain.UsageLimits, error)
}

type LimitsStore interface {
	LimitsReader
	Save(limits domain.UsageLimits) error
}

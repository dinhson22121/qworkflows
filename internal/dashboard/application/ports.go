package application

import (
	"context"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	qgateapp "github.com/dinhson22121/qworkflows/internal/qgateruns/application"
)

type AgentLister interface {
	Execute(now time.Time) []agentsapp.Summary
}

type QgateReader interface {
	Execute() qgateapp.Snapshot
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
	Read() (Limits, bool)
}

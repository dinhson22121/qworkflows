package application

import (
	"errors"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

type AgentLister interface {
	Execute(now time.Time) []agentsapp.Summary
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

package application

import (
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

type Range string

const (
	RangeLive  Range = "live"
	RangeToday Range = "today"
	RangeWeek  Range = "week"
)

func ParseRange(raw string) Range {
	switch Range(raw) {
	case RangeToday:
		return RangeToday
	case RangeWeek:
		return RangeWeek
	default:
		return RangeLive
	}
}

type Overview struct {
	RunningCount    int
	LeadCount       int
	SubagentCount   int
	WaitingAgentIDs []string
	UnpricedModels  []string
	Desks           []FloorDesk
	OverflowAgents  int
	Sources         []DataSource
	Companion       Companion
	Projects        []RecentProject
}

type FloorDesk struct {
	Slot     int
	Zone     string
	ID       string
	Type     string
	IsLead   bool
	Family   string
	Model    string
	Activity Activity
}

type RecentProject struct {
	Name         string
	LastActivity time.Time
	LatestLeadID string
}

type ModelUsage struct {
	Family  string
	Tokens  int64
	Agents  int
	Percent int
	Cost    float64
}

type Activity = agentsapp.Activity

const SourceClaudeCode = agentsapp.ToolClaudeCode

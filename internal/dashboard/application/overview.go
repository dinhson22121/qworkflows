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

const todayRange = 1

type OverviewQuery struct {
	Days int
}

type Overview struct {
	Days          int
	Ranges        []int
	Total         UsageTally
	Today         UsageTally
	Trend         []TrendPoint
	Models        []UsageShare
	Top           []SpendGroup
	BurnPerMinute int64
	Limits        Limits
	Budget        BudgetStatus
	Working       []AgentCard
	WorkingCount  int
	More          int
	Waiting       []string
	Tickets       []string
	Sources       []DataSource
	Companion     Companion
}

type TrendPoint struct {
	At     time.Time
	Tokens int64
	Cost   float64
}

type SpendGroup struct {
	UsageTally
	Name string
}

type AgentCard struct {
	UsageTally
	ID           string
	Type         string
	Model        string
	Family       string
	Task         string
	Project      string
	Running      bool
	Activity     Activity
	FirstSeen    time.Time
	LastActivity time.Time
}

type ModelUsage struct {
	Family  string
	Tokens  int64
	Agents  int
	Percent int
	Cost    float64
}

type Activity = agentsapp.Activity

const (
	SourceClaudeCode = agentsapp.ToolClaudeCode
	ActivityReplied  = agentsapp.ActivityReplied
)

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

type StageState string

const (
	StageDone    StageState = "done"
	StageNow     StageState = "now"
	StageTodo    StageState = "todo"
	StageFailed  StageState = "failed"
	StageSkipped StageState = "skipped"
)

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

type Stage struct {
	Key   string
	State StageState
}

type Segment struct {
	Family  string
	Tokens  int64
	Percent int
	Cost    float64
}

type Role struct {
	IsLead    bool
	Family    string
	Model     string
	AgentType string
	Tokens    int64
	Cost      float64
	Duration  time.Duration
	Partial   bool
}

type WorkCard struct {
	Key        string
	Project    string
	Sources    []string
	Title      string
	Branch     string
	Running    bool
	Stages     []Stage
	Place      string
	Path       string
	PRNumber   int
	Tokens     int64
	Cost       float64
	AgentCount int
	Duration   time.Duration
	Partial    bool
	Segments   []Segment
	Roles      []Role
}

type Activity = agentsapp.Activity

const SourceClaudeCode = agentsapp.ToolClaudeCode

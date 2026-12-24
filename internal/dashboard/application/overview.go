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
	Range       Range
	KPIs        KPIs
	Rooms       []Room
	Models      []ModelUsage
	TotalTokens int64
	TotalCost   float64
	Work        []WorkCard
	Agents      []AgentRow
}

type KPIs struct {
	RunningAgents    int
	Leads            int
	Subagents        int
	WorkInProgress   int
	WaitingForUser   int
	Tokens           int64
	TopFamily        string
	TopFamilyPercent int
	Sessions         int
	Projects         int
}

type Room struct {
	Name    string
	Branch  string
	Project string
	Sources []string
	Agents  []AgentCard
}

type AgentCard struct {
	ID       string
	Type     string
	Family   string
	Model    string
	Task     string
	Project  string
	Source   string
	Duration time.Duration
	Tokens   int64
	Partial  bool
	Started  time.Time
	Activity Activity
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

type AgentRow struct {
	ID       string
	Type     string
	Activity Activity
	Started  time.Time
	Family   string
	Model    string
	Task     string
	Project  string
	Source   string
	Duration time.Duration
	Tokens   int64
}

type Activity = agentsapp.Activity

const SourceClaudeCode = agentsapp.ToolClaudeCode

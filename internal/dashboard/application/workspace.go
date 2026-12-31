package application

import (
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

type Workspace struct {
	KPIs        WorkspaceKPIs
	Limits      Limits
	Agents      []WorkspaceAgent
	Graph       Graph
	Feed        []FeedEntry
	Console     []ConsoleLine
	Models      []ModelUsage
	TotalTokens int64
	TotalCost   float64
	SelectedID  string
	TerminalID  string
	Recent      []agentsapp.Summary
}

type WorkspaceKPIs struct {
	RunningAgents int
	Leads         int
	Subagents     int
	TokensToday   int64
	TopFamily     string
	TopPercent    int
}

type Limits struct {
	FiveHour *LimitUsage
	SevenDay *LimitUsage
}

type LimitUsage struct {
	Percent  int
	ResetsAt time.Time
	ResetsIn time.Duration
}

type WorkspaceAgent struct {
	ID       string
	Activity Activity
	Type     string
	Family   string
	Model    string
	Task     string
	Tokens   int64
	Selected bool
}

type Graph struct {
	Leads           []GraphLead
	HiddenLeads     int
	HiddenSubagents int
}

type GraphLead struct {
	ID         string
	Type       string
	Tool       string
	Project    string
	Family     string
	Model      string
	Task       string
	Activity   Activity
	Running    bool
	Tokens     int64
	Delegating bool
	Subagents  []GraphNode
	Hidden     int
	FirstSeen  time.Time
}

type GraphNode struct {
	ID       string
	Activity Activity
	Running  bool
	Type     string
	Family   string
	Model    string
	Task     string
	Tokens   int64

	FirstSeen time.Time
}

type FeedKind string

const (
	FeedStarted  FeedKind = "started"
	FeedFinished FeedKind = "finished"
)

type FeedEntry struct {
	At   time.Time
	Type string
	Kind FeedKind
	Text string
}

type ConsoleLine struct {
	At     time.Time
	Type   string
	Kind   string
	Detail string
}

package application

import "time"

type Workspace struct {
	QgateConnected bool
	KPIs           WorkspaceKPIs
	Limits         *Limits
	Agents         []WorkspaceAgent
	Graph          Graph
	Feed           []FeedEntry
	Models         []ModelUsage
	TotalTokens    int64
	TotalCost      float64
	SelectedID     string
}

type WorkspaceKPIs struct {
	RunningAgents int
	Leads         int
	Subagents     int
	QgateRuns     int
	TokensToday   int64
	TopFamily     string
	TopPercent    int
}

type Limits struct {
	FiveHourPercent int
	FiveHourResets  time.Duration
	SevenDayPercent int
	SevenDayResets  time.Time
}

type WorkspaceAgent struct {
	ID       string
	Team     string
	Type     string
	Family   string
	Model    string
	Task     string
	Tokens   int64
	Selected bool
}

type Graph struct {
	LeadID     string
	LeadFamily string
	Nodes      []GraphNode
}

type GraphNode struct {
	ID     string
	Team   string
	Type   string
	Family string
}

type FeedKind string

const (
	FeedStarted  FeedKind = "started"
	FeedFinished FeedKind = "finished"
)

type FeedEntry struct {
	At   time.Time
	Team string
	Kind FeedKind
	Text string
}

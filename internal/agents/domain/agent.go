package domain

import (
	"crypto/sha256"
	"maps"
	"slices"
	"time"
)

type Kind string

const (
	KindLead     Kind = "lead"
	KindSubagent Kind = "subagent"
)

type Status string

const (
	StatusRunning  Status = "running"
	StatusFinished Status = "finished"
)

const (
	RunningWindowLead     = 2 * time.Minute
	RunningWindowSubagent = 15 * time.Minute
	RunningWindowTurn     = 15 * time.Minute
	RunningWindowTool     = 30 * time.Minute
	MaxMessages           = 500
)

type messageUsage struct {
	Model string
	Usage TokenUsage
	Fast  bool
	At    time.Time
}

type Agent struct {
	ID                string
	Kind              Kind
	ParentID          string
	Sandbox           string
	Tool              string
	ProjectDir        string
	Project           string
	Cwd               string
	Branch            string
	AgentType         string
	Description       string
	Model             string
	Finished          bool
	Epoch             int
	FirstSeen         time.Time
	LastActivity      time.Time
	LastFailureAt     time.Time
	Tokens            map[string]TokenUsage
	Messages          []Message
	TranscriptPath    string
	MessagesCompacted bool

	usageByMessage    map[string]messageUsage
	unkeyedUsage      []messageUsage
	seenBlocks        map[[sha256.Size]byte]struct{}
	hasUsage          bool
	metaModel         string
	modelObserved     bool
	projectFromCwd    bool
	sessionTitle      string
	renamed           bool
	request           string
	requestSaysEnough bool
	nextSeq           int64
	pending           []pendingTool
	turn              turnState
}

func NewLead(sessionID, projectDir string) *Agent {
	return newAgent(KindLead, sessionID, "", projectDir)
}

func NewSubagent(agentID, parentSessionID, projectDir string) *Agent {
	return newAgent(KindSubagent, agentID, parentSessionID, projectDir)
}

func newAgent(kind Kind, id, parentID, projectDir string) *Agent {
	return &Agent{
		ID:             id,
		Kind:           kind,
		ParentID:       parentID,
		ProjectDir:     projectDir,
		Project:        ProjectFromDir(projectDir),
		Tokens:         map[string]TokenUsage{},
		usageByMessage: map[string]messageUsage{},
		seenBlocks:     map[[sha256.Size]byte]struct{}{},
	}
}

func (a *Agent) TotalTokens() TokenUsage {
	var total TokenUsage
	for _, usage := range a.Tokens {
		total = total.Add(usage)
	}
	return total
}

func (a *Agent) IsPartial() bool {
	return !a.hasUsage
}

func (a *Agent) LastSeq() int64 {
	return a.nextSeq
}

func (a *Agent) CompactMessages() {
	a.Messages = nil
	a.seenBlocks = nil
	a.MessagesCompacted = true
}

func (a *Agent) Status(now time.Time) Status {
	if a.Finished || a.LastActivity.IsZero() {
		return StatusFinished
	}
	if now.Sub(a.LastActivity) < a.runningWindow() {
		return StatusRunning
	}
	return StatusFinished
}

func (a *Agent) Duration(now time.Time) time.Duration {
	if a.FirstSeen.IsZero() {
		return 0
	}
	end := a.LastActivity
	if a.Status(now) == StatusRunning {
		end = now
	}
	return max(end.Sub(a.FirstSeen), 0)
}

func (a *Agent) Clone() *Agent {
	clone := a.CloneWithoutMessages()
	clone.Messages = slices.Clone(a.Messages)
	return clone
}

func (a *Agent) CloneWithoutMessages() *Agent {
	clone := *a
	clone.Tokens = maps.Clone(a.Tokens)
	clone.Messages = nil
	clone.usageByMessage = maps.Clone(a.usageByMessage)
	clone.unkeyedUsage = slices.Clone(a.unkeyedUsage)
	clone.seenBlocks = nil
	return &clone
}

func (a *Agent) runningWindow() time.Duration {
	switch {
	case len(a.pending) > 0:
		return RunningWindowTool
	case a.turn == turnWorking:
		return RunningWindowTurn
	case a.turn == turnEnded && a.Kind == KindSubagent:
		return 0
	case a.Kind == KindLead:
		return RunningWindowLead
	default:
		return RunningWindowSubagent
	}
}

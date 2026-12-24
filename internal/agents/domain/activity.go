package domain

import (
	"slices"
	"strings"
	"time"
)

type ActivityKind string

const (
	ActivityThinking   ActivityKind = "thinking"
	ActivityReading    ActivityKind = "reading"
	ActivityEditing    ActivityKind = "editing"
	ActivityTesting    ActivityKind = "testing"
	ActivityBuilding   ActivityKind = "building"
	ActivityReviewing  ActivityKind = "reviewing"
	ActivityVersioning ActivityKind = "versioning"
	ActivityWeb        ActivityKind = "web"
	ActivityDelegating ActivityKind = "delegating"
	ActivityRunning    ActivityKind = "running"
	ActivityTool       ActivityKind = "tool"
	ActivityWaiting    ActivityKind = "waiting"
	ActivityReplied    ActivityKind = "replied"
)

const reviewerSuffix = "reviewer"

type Activity struct {
	Kind   ActivityKind
	Detail string
	Since  time.Time
}

type pendingTool struct {
	id       string
	activity Activity
}

type turnState int

const (
	turnUnknown turnState = iota
	turnWorking
	turnEnded
)

var toolActivities = map[string]ActivityKind{
	"Read": ActivityReading, "Grep": ActivityReading, "Glob": ActivityReading, "LSP": ActivityReading,
	"Edit": ActivityEditing, "MultiEdit": ActivityEditing, "Write": ActivityEditing, "NotebookEdit": ActivityEditing,
	"WebFetch": ActivityWeb, "WebSearch": ActivityWeb,
	"Agent": ActivityDelegating, "Task": ActivityDelegating, "SendMessage": ActivityDelegating,
	"read_file": ActivityReading, "view_file": ActivityReading, "list_dir": ActivityReading, "grep_search": ActivityReading,
	"edit_file": ActivityEditing, "write_file": ActivityEditing, "write_to_file": ActivityEditing,
	"search_web": ActivityWeb, "read_url_content": ActivityWeb,
	"invoke_subagent": ActivityDelegating, "send_message": ActivityDelegating,
	"manage_task": ActivityRunning, "command_status": ActivityRunning,
	"AskUserQuestion": ActivityWaiting, "ExitPlanMode": ActivityWaiting,
}

var turnEndingTools = []string{"SubagentHandback", "Yield"}

func classifyTool(name, command string) ActivityKind {
	if name == toolBash {
		return classifyCommand(command)
	}
	if kind, known := toolActivities[name]; known {
		return kind
	}
	return ActivityTool
}

func (a *Agent) Activity() Activity {
	current := a.rawActivity()
	if current.Kind == ActivityReading && strings.HasSuffix(a.AgentType, reviewerSuffix) {
		current.Kind = ActivityReviewing
	}
	return current
}

func (a *Agent) rawActivity() Activity {
	if count := len(a.pending); count > 0 {
		return a.pending[count-1].activity
	}
	if a.turn == turnEnded {
		return Activity{Kind: ActivityReplied, Since: a.LastActivity}
	}
	return Activity{Kind: ActivityThinking, Since: a.LastActivity}
}

func (a *Agent) observeTurn(entry Entry) {
	switch {
	case entry.Interrupted:
		a.pending = nil
		a.turn = turnEnded
	case entry.Role == RoleUser && entry.StartsTurn:
		a.pending = nil
		a.turn = turnWorking
	case entry.Role == RoleAssistant && entry.EndsTurn:
		a.pending = nil
		a.turn = turnEnded
	case entry.Role == RoleAssistant && entry.StopReason != "":
		a.turn = turnWorking
	}
}

func (a *Agent) startTool(entry Entry, block Block) {
	if slices.Contains(turnEndingTools, block.ToolName) {
		a.pending = nil
		a.turn = turnEnded
		return
	}
	a.turn = turnWorking
	a.pending = append(slices.Clone(a.pending), pendingTool{
		id:       block.ToolUseID,
		activity: Activity{Kind: block.Activity, Detail: block.Detail, Since: entry.Timestamp},
	})
}

func (a *Agent) observeOutcome(entry Entry, block Block) {
	a.LastFailureAt = time.Time{}
	if block.IsError {
		a.LastFailureAt = entry.Timestamp
	}
}

func (a *Agent) finishTool(id string) {
	a.pending = slices.DeleteFunc(slices.Clone(a.pending), func(tool pendingTool) bool { return tool.id == id })
}

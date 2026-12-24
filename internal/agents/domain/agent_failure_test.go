package domain

import (
	"testing"
	"time"
)

func toolRound(agent *Agent, id string, at time.Time, failed bool) {
	agent.ApplyEntry(Entry{Role: RoleAssistant, Timestamp: at, Blocks: []Block{{Kind: BlockToolUse, ToolName: "Bash", ToolUseID: id}}})
	agent.ApplyEntry(Entry{Role: RoleUser, Timestamp: at.Add(time.Second), Blocks: []Block{{Kind: BlockToolResult, ToolUseID: id, IsError: failed}}})
}

func TestLastFailureFollowsTheLatestToolResult(t *testing.T) {
	agent := NewLead("session", "-tmp-demo")
	start := time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)

	toolRound(agent, "one", start, true)
	if !agent.LastFailureAt.Equal(start.Add(time.Second)) {
		t.Fatalf("after a failed tool LastFailureAt = %v", agent.LastFailureAt)
	}

	toolRound(agent, "two", start.Add(time.Minute), false)
	if !agent.LastFailureAt.IsZero() {
		t.Fatalf("after a successful tool LastFailureAt = %v, want zero", agent.LastFailureAt)
	}
}

func TestResetTranscriptForgetsTheFailure(t *testing.T) {
	agent := NewLead("session", "-tmp-demo")
	toolRound(agent, "one", time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC), true)

	agent.ResetTranscript()

	if !agent.LastFailureAt.IsZero() {
		t.Fatalf("LastFailureAt = %v after reset", agent.LastFailureAt)
	}
}

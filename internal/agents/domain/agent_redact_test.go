package domain

import (
	"strings"
	"testing"
)

var metaSecretValue = "sk_" + "live_" + strings.Repeat("a", 24)

func TestApplyMetaRedactsDescriptionAndAgentType(t *testing.T) {
	sub := NewSubagent("agent-1", "session-1", "/work/qworkflows")

	sub.ApplyMeta(SubagentMeta{AgentType: "deploy " + metaSecretValue, Description: "QES-143 rotate " + metaSecretValue + " now"})

	if want := "QES-143 rotate " + RedactedMarker + " now"; sub.Description != want {
		t.Fatalf("Description = %q, want %q", sub.Description, want)
	}
	if strings.Contains(sub.AgentType, metaSecretValue) {
		t.Fatalf("AgentType keeps the secret: %q", sub.AgentType)
	}
}

func TestApplyMetaKeepsPlainDescriptionIncludingTicketPrefix(t *testing.T) {
	sub := NewSubagent("agent-1", "session-1", "/work/qworkflows")

	sub.ApplyMeta(SubagentMeta{AgentType: "qa-scan", Description: "QES-143 new content"})

	if sub.Description != "QES-143 new content" {
		t.Fatalf("Description = %q, want unchanged", sub.Description)
	}
}

func TestBranchFromEntryIsRedacted(t *testing.T) {
	sub := NewSubagent("agent-1", "session-1", "/work/qworkflows")

	sub.ApplyEntry(Entry{Role: RoleUser, GitBranch: "token=abcdef123456"})

	if want := "token=" + RedactedMarker; sub.Branch != want {
		t.Fatalf("Branch = %q, want %q", sub.Branch, want)
	}
}

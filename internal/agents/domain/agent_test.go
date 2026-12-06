package domain

import (
	"testing"
	"time"
)

var (
	baseTime = time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)
)

func TestNewLeadSetsIdentityAndProjectFromDir(t *testing.T) {
	lead := NewLead("sess-1", "-Users-dinhson-Projects-linhtinh")

	if lead.Kind != KindLead || lead.ID != "sess-1" || lead.ParentID != "" {
		t.Fatalf("unexpected lead identity: %+v", lead)
	}
	if lead.Project != "linhtinh" || lead.ProjectDir != "-Users-dinhson-Projects-linhtinh" {
		t.Fatalf("unexpected lead project: %+v", lead)
	}
	if lead.Tokens == nil || lead.Messages != nil {
		t.Fatalf("expected initialised token map and no messages, got %+v", lead)
	}
}

func TestNewSubagentRecordsParentSession(t *testing.T) {
	sub := NewSubagent("agent-7", "sess-1", "-p-q")

	if sub.Kind != KindSubagent || sub.ID != "agent-7" || sub.ParentID != "sess-1" {
		t.Fatalf("unexpected subagent identity: %+v", sub)
	}
	if sub.Project != "q" {
		t.Fatalf("Project = %q, want %q", sub.Project, "q")
	}
}

func TestAgentStatusFollowsKindWindowAndFinishedFlag(t *testing.T) {
	tests := []struct {
		name  string
		agent func() *Agent
		now   time.Time
		want  Status
	}{
		{
			name: "lead active within two minutes",
			agent: func() *Agent {
				lead := NewLead("s", "-p")
				lead.LastActivity = baseTime
				return lead
			},
			now:  baseTime.Add(RunningWindowLead - time.Second),
			want: StatusRunning,
		},
		{
			name: "lead idle beyond two minutes",
			agent: func() *Agent {
				lead := NewLead("s", "-p")
				lead.LastActivity = baseTime
				return lead
			},
			now:  baseTime.Add(RunningWindowLead),
			want: StatusFinished,
		},
		{
			name: "subagent active after five minutes",
			agent: func() *Agent {
				sub := NewSubagent("agent-1", "s", "-p")
				sub.LastActivity = baseTime
				return sub
			},
			now:  baseTime.Add(5 * time.Minute),
			want: StatusRunning,
		},
		{
			name: "subagent idle beyond fifteen minutes",
			agent: func() *Agent {
				sub := NewSubagent("agent-1", "s", "-p")
				sub.LastActivity = baseTime
				return sub
			},
			now:  baseTime.Add(RunningWindowSubagent + time.Second),
			want: StatusFinished,
		},
		{
			name: "meta marks subagent finished even when recent",
			agent: func() *Agent {
				sub := NewSubagent("agent-1", "s", "-p")
				sub.LastActivity = baseTime
				sub.Finished = true
				return sub
			},
			now:  baseTime,
			want: StatusFinished,
		},
		{
			name: "no activity recorded is finished",
			agent: func() *Agent {
				return NewSubagent("agent-1", "s", "-p")
			},
			now:  baseTime,
			want: StatusFinished,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.agent().Status(tt.now); got != tt.want {
				t.Fatalf("Status() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAgentDurationIsNeverNegativeAndTracksStatus(t *testing.T) {
	tests := []struct {
		name  string
		first time.Time
		last  time.Time
		now   time.Time
		want  time.Duration
	}{
		{name: "no first seen is zero", first: time.Time{}, last: baseTime, now: baseTime, want: 0},
		{name: "finished uses last activity", first: baseTime, last: baseTime.Add(3 * time.Minute), now: baseTime.Add(time.Hour), want: 3 * time.Minute},
		{name: "running uses now", first: baseTime, last: baseTime, now: baseTime.Add(time.Minute), want: time.Minute},
		{name: "last before first clamps to zero", first: baseTime, last: baseTime.Add(-time.Minute), now: baseTime.Add(time.Hour), want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lead := NewLead("s", "-p")
			lead.FirstSeen = tt.first
			lead.LastActivity = tt.last

			if got := lead.Duration(tt.now); got != tt.want {
				t.Fatalf("Duration() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAgentTeamUsesLeadConstantOrResolver(t *testing.T) {
	resolver := NewTeamResolver([]TeamRule{{Pattern: "*build-resolver", Team: "dev"}})
	lead := NewLead("s", "-p")
	sub := NewSubagent("agent-1", "s", "-p")
	sub.AgentType = "java-build-resolver"
	unnamed := NewSubagent("agent-2", "s", "-p")

	if got := lead.Team(resolver); got != TeamLead {
		t.Fatalf("lead Team() = %q, want %q", got, TeamLead)
	}
	if got := sub.Team(resolver); got != "dev" {
		t.Fatalf("subagent Team() = %q, want %q", got, "dev")
	}
	if got := unnamed.Team(resolver); got != TeamOther {
		t.Fatalf("unnamed subagent Team() = %q, want %q", got, TeamOther)
	}
}

func TestAgentTotalTokensSumsAcrossModels(t *testing.T) {
	lead := NewLead("s", "-p")
	lead.Tokens["claude-opus-5-5"] = TokenUsage{Input: 1, Output: 2}
	lead.Tokens["claude-haiku-5-5"] = TokenUsage{CacheRead: 3, CacheCreation: 4}

	total := lead.TotalTokens()

	if total != (TokenUsage{Input: 1, Output: 2, CacheRead: 3, CacheCreation: 4}) {
		t.Fatalf("TotalTokens() = %+v", total)
	}
}

func TestAgentIsPartialUntilUsageRecorded(t *testing.T) {
	lead := NewLead("s", "-p")
	if !lead.IsPartial() {
		t.Fatal("IsPartial() = false before any usage, want true")
	}

	lead.ApplyEntry(Entry{Role: RoleAssistant, MessageID: "m1", Usage: &TokenUsage{Input: 1}})

	if lead.IsPartial() {
		t.Fatal("IsPartial() = true after usage recorded, want false")
	}
}

func TestAgentCloneIsIndependentSnapshot(t *testing.T) {
	original := NewLead("s", "-p")
	original.ApplyEntry(Entry{Role: RoleAssistant, MessageID: "m1", Model: "claude-opus-5-5", Usage: &TokenUsage{Output: 5}})
	original.ApplyEntry(Entry{Role: RoleUser, Blocks: []Block{{Kind: BlockText, Text: "before"}}})

	snapshot := original.Clone()
	original.Tokens["claude-opus-5-5"] = TokenUsage{Output: 999}
	original.Messages[0].Text = "changed"
	original.ApplyEntry(Entry{Role: RoleAssistant, MessageID: "m2", Model: "claude-opus-5-5", Usage: &TokenUsage{Output: 1}})

	if snapshot.Tokens["claude-opus-5-5"].Output != 5 {
		t.Fatalf("snapshot tokens changed: %+v", snapshot.Tokens)
	}
	if snapshot.Messages[0].Text != "before" || len(snapshot.Messages) != 1 {
		t.Fatalf("snapshot messages changed: %+v", snapshot.Messages)
	}
	if snapshot.usageByMessage["m2"] != (messageUsage{}) {
		t.Fatalf("snapshot usage map shared with original: %+v", snapshot.usageByMessage)
	}
}

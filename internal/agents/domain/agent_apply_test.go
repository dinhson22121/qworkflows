package domain

import (
	"strconv"
	"testing"
	"time"
)

func assistantLine(messageID, model, usage, timestamp string) string {
	return `{"type":"assistant","timestamp":"` + timestamp + `","message":{"id":"` + messageID +
		`","model":"` + model + `","content":[{"type":"text","text":"hi"}],"usage":` + usage + `}}`
}

func usageJSON(input, output int64) string {
	return `{"input_tokens":` + strconv.FormatInt(input, 10) + `,"output_tokens":` + strconv.FormatInt(output, 10) +
		`,"cache_read_input_tokens":0,"cache_creation_input_tokens":0}`
}

func TestApplyMetaSetsSubagentFields(t *testing.T) {
	sub := NewSubagent("agent-1", "s", "-p")

	sub.ApplyMeta(SubagentMeta{AgentType: "code-reviewer", Description: "review", Model: "claude-opus-5-5", Finished: true})

	if sub.AgentType != "code-reviewer" || sub.Description != "review" || sub.Model != "claude-opus-5-5" || !sub.Finished {
		t.Fatalf("ApplyMeta() did not set fields: %+v", sub)
	}
}

func TestApplyMetaWithoutModelKeepsExistingModel(t *testing.T) {
	sub := NewSubagent("agent-1", "s", "-p")
	sub.ApplyEntry(mustParseEntry(t, assistantLine("m1", "claude-haiku-5-5", usageJSON(1, 1), "2026-01-02T03:00:00Z")))

	sub.ApplyMeta(SubagentMeta{AgentType: "Explore"})

	if sub.Model != "claude-haiku-5-5" {
		t.Fatalf("Model = %q, want entry model kept", sub.Model)
	}
}

func TestModelPrecedenceBetweenMetaAndAssistantEntries(t *testing.T) {
	tests := []struct {
		name  string
		meta  *SubagentMeta
		model []string
		want  string
	}{
		{name: "last assistant model wins without meta", model: []string{"claude-sonnet-4", "claude-opus-5-5"}, want: "claude-opus-5-5"},
		{name: "empty entry model is ignored", model: []string{"claude-sonnet-4", ""}, want: "claude-sonnet-4"},
		{name: "meta model is used before the first entry", meta: &SubagentMeta{Model: "opus"}, want: "opus"},
		{name: "transcript model beats the meta model", meta: &SubagentMeta{Model: "claude-opus-5-5"}, model: []string{"claude-haiku-5-5"}, want: "claude-haiku-5-5"},
		{name: "synthetic entries do not name a model", model: []string{"claude-sonnet-5-5", "<synthetic>"}, want: "claude-sonnet-5-5"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sub := NewSubagent("agent-1", "s", "-p")
			if tt.meta != nil {
				sub.ApplyMeta(*tt.meta)
			}
			for _, model := range tt.model {
				sub.ApplyEntry(Entry{Role: RoleAssistant, Model: model})
			}

			if sub.Model != tt.want {
				t.Fatalf("Model = %q, want %q", sub.Model, tt.want)
			}
		})
	}
}

func TestApplyEntryTracksTimestampBounds(t *testing.T) {
	lead := NewLead("s", "-p")
	first := baseTime.Add(-time.Hour)
	last := baseTime.Add(time.Hour)

	lead.ApplyEntry(Entry{Timestamp: baseTime})
	lead.ApplyEntry(Entry{Timestamp: last})
	lead.ApplyEntry(Entry{Timestamp: first})
	lead.ApplyEntry(Entry{})

	if !lead.FirstSeen.Equal(first) || !lead.LastActivity.Equal(last) {
		t.Fatalf("FirstSeen=%v LastActivity=%v, want %v and %v", lead.FirstSeen, lead.LastActivity, first, last)
	}
}

func TestApplyEntryUpdatesProjectAndBranchFromCwd(t *testing.T) {
	tests := []struct {
		name        string
		entries     []Entry
		wantProject string
		wantCwd     string
		wantBranch  string
	}{
		{
			name:        "cwd base becomes project",
			entries:     []Entry{{Cwd: "/a/b/qworkflows", GitBranch: "TM-17-x"}},
			wantProject: "qworkflows",
			wantCwd:     "/a/b/qworkflows",
			wantBranch:  "TM-17-x",
		},
		{
			name:        "entries without cwd keep the directory fallback",
			entries:     []Entry{{GitBranch: "main"}},
			wantProject: "demo",
			wantCwd:     "",
			wantBranch:  "main",
		},
		{
			name:        "project sticks to first cwd while cwd follows latest",
			entries:     []Entry{{Cwd: "/x/first"}, {Cwd: "/x/second"}},
			wantProject: "first",
			wantCwd:     "/x/second",
			wantBranch:  "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lead := NewLead("s", "-Users-alice-Projects-demo")
			for _, entry := range tt.entries {
				lead.ApplyEntry(entry)
			}

			if lead.Project != tt.wantProject || lead.Cwd != tt.wantCwd || lead.Branch != tt.wantBranch {
				t.Fatalf("project=%q cwd=%q branch=%q, want %q %q %q", lead.Project, lead.Cwd, lead.Branch, tt.wantProject, tt.wantCwd, tt.wantBranch)
			}
		})
	}
}

func TestProjectNameIsNotOverwrittenByLaterCwd(t *testing.T) {
	lead := NewLead("s", "-home-alice-my-project")

	lead.ApplyEntry(Entry{Cwd: "/home/alice/my-project"})
	lead.ApplyEntry(Entry{Cwd: "/home/alice/other"})

	if lead.Project != "my-project" || lead.Cwd != "/home/alice/other" {
		t.Fatalf("project=%q cwd=%q, want my-project and /home/alice/other", lead.Project, lead.Cwd)
	}
}

func TestUsageDeduplicatesRepeatedLinesOfOneMessage(t *testing.T) {
	lead := NewLead("s", "-p")
	line := assistantLine("msg_1", "claude-opus-5-5", usageJSON(1, 2), "2026-01-02T03:00:00Z")

	for range 3 {
		lead.ApplyEntry(mustParseEntry(t, line))
	}

	want := TokenUsage{Input: 1, Output: 2}
	if got := lead.Tokens["claude-opus-5-5"]; got != want {
		t.Fatalf("tokens = %+v, want %+v (counted once)", got, want)
	}
}

func TestUsageReplacesEarlierValueWhenMessageIdRepeats(t *testing.T) {
	lead := NewLead("s", "-p")

	lead.ApplyEntry(mustParseEntry(t, assistantLine("msg_1", "claude-opus-5-5", usageJSON(1, 2), "2026-01-02T03:00:00Z")))
	lead.ApplyEntry(mustParseEntry(t, assistantLine("msg_1", "claude-opus-5-5", usageJSON(1, 50), "2026-01-02T03:00:01Z")))

	if got := lead.Tokens["claude-opus-5-5"]; got != (TokenUsage{Input: 1, Output: 50}) {
		t.Fatalf("tokens = %+v, want latest usage only", got)
	}
}

func TestUsageMovesToNewModelBucketWhenIdChangesModel(t *testing.T) {
	lead := NewLead("s", "-p")
	lead.ApplyEntry(Entry{MessageID: "m1", Model: "claude-sonnet-4", Usage: &TokenUsage{Output: 10}})

	lead.ApplyEntry(Entry{MessageID: "m1", Model: "claude-opus-5-5", Usage: &TokenUsage{Output: 4}})

	if got := lead.Tokens["claude-sonnet-4"].Output; got != 0 {
		t.Fatalf("old bucket output = %d, want 0", got)
	}
	if got := lead.Tokens["claude-opus-5-5"].Output; got != 4 {
		t.Fatalf("new bucket output = %d, want 4", got)
	}
}

func TestUsageWithoutMessageIdIsAddedPerEntry(t *testing.T) {
	lead := NewLead("s", "-p")

	lead.ApplyEntry(Entry{Model: "claude-haiku-5-5", Usage: &TokenUsage{Input: 3}})
	lead.ApplyEntry(Entry{Model: "claude-haiku-5-5", Usage: &TokenUsage{Input: 3}})

	if got := lead.Tokens["claude-haiku-5-5"].Input; got != 6 {
		t.Fatalf("input = %d, want 6", got)
	}
}

func TestEntryWithoutUsageLeavesTokensUntouched(t *testing.T) {
	lead := NewLead("s", "-p")

	lead.ApplyEntry(Entry{Role: RoleUser, MessageID: "m1"})

	if len(lead.Tokens) != 0 || !lead.IsPartial() {
		t.Fatalf("tokens=%+v partial=%v, want untouched", lead.Tokens, lead.IsPartial())
	}
}

func TestApplyMetaAfterEntriesKeepsTranscriptModel(t *testing.T) {
	sub := NewSubagent("agent-1", "s", "-p")
	sub.ApplyEntry(Entry{Role: RoleAssistant, Model: "claude-sonnet-5-5"})

	sub.ApplyMeta(SubagentMeta{Model: "claude-opus-5-5"})

	if sub.Model != "claude-sonnet-5-5" {
		t.Fatalf("Model = %q, want the transcript model", sub.Model)
	}
}

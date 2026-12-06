package domain

import "testing"

func TestResetTranscriptClearsTranscriptButKeepsMetadata(t *testing.T) {
	sub := NewSubagent("agent-1", "s", "-home-alice-my-project")
	sub.ApplyMeta(SubagentMeta{AgentType: "explore", Description: "scan", Finished: true})
	sub.ApplyEntry(Entry{Role: RoleUser, Cwd: "/home/alice/my-project", GitBranch: "main", Timestamp: baseTime,
		Blocks: []Block{{Kind: BlockText, Text: "one"}}})
	sub.ApplyEntry(Entry{Role: RoleAssistant, MessageID: "m1", Model: "claude-haiku-5-5", Timestamp: baseTime,
		Usage: &TokenUsage{Input: 4, Output: 2}})

	sub.ResetTranscript()

	if len(sub.Messages) != 0 || sub.TotalTokens().Total() != 0 || !sub.IsPartial() {
		t.Fatalf("transcript not cleared: messages=%d tokens=%+v partial=%v", len(sub.Messages), sub.Tokens, sub.IsPartial())
	}
	if !sub.FirstSeen.IsZero() || !sub.LastActivity.IsZero() {
		t.Fatalf("timestamps not cleared: first=%v last=%v", sub.FirstSeen, sub.LastActivity)
	}
	if sub.AgentType != "explore" || sub.Description != "scan" || !sub.Finished {
		t.Fatalf("meta lost: type=%q description=%q finished=%v", sub.AgentType, sub.Description, sub.Finished)
	}
	if sub.Project != "my-project" || sub.Cwd != "/home/alice/my-project" || sub.Branch != "main" {
		t.Fatalf("context lost: project=%q cwd=%q branch=%q", sub.Project, sub.Cwd, sub.Branch)
	}
	if sub.Epoch != 1 {
		t.Fatalf("Epoch = %d, want 1", sub.Epoch)
	}
}

func TestResetTranscriptKeepsMessageSequenceMonotonic(t *testing.T) {
	lead := NewLead("s", "-p")
	before := lead.ApplyEntry(Entry{Role: RoleUser, Blocks: []Block{{Kind: BlockText, Text: "a"}, {Kind: BlockText, Text: "b"}}})

	lead.ResetTranscript()
	after := lead.ApplyEntry(Entry{Role: RoleUser, Blocks: []Block{{Kind: BlockText, Text: "c"}}})

	if after[0].Seq <= before[1].Seq {
		t.Fatalf("seq after reset = %d, want greater than %d", after[0].Seq, before[1].Seq)
	}
}

func TestResetTranscriptIncrementsEpochEachTime(t *testing.T) {
	lead := NewLead("s", "-p")

	lead.ResetTranscript()
	lead.ResetTranscript()

	if lead.Epoch != 2 {
		t.Fatalf("Epoch = %d, want 2", lead.Epoch)
	}
}

func TestResetTranscriptDropsTranscriptModelUnlessFromMeta(t *testing.T) {
	transcriptOnly := NewLead("s", "-p")
	transcriptOnly.ApplyEntry(Entry{Model: "claude-sonnet-4"})
	fromMeta := NewSubagent("agent-1", "s", "-p")
	fromMeta.ApplyMeta(SubagentMeta{Model: "claude-opus-5-5"})

	transcriptOnly.ResetTranscript()
	fromMeta.ResetTranscript()

	if transcriptOnly.Model != "" {
		t.Fatalf("transcript model = %q, want cleared", transcriptOnly.Model)
	}
	if fromMeta.Model != "claude-opus-5-5" {
		t.Fatalf("meta model = %q, want kept", fromMeta.Model)
	}
}

func TestResetTranscriptClearsDedupeState(t *testing.T) {
	lead := NewLead("s", "-p")
	line := mustParseEntry(t, toolLineCommand)
	lead.ApplyEntry(line)

	lead.ResetTranscript()
	changed := lead.ApplyEntry(line)

	if len(changed) != 1 || len(lead.Messages) != 1 {
		t.Fatalf("changed=%d messages=%d, want the replayed line to apply again", len(changed), len(lead.Messages))
	}
}

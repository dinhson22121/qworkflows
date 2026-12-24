package domain

import "testing"

func TestAgentCloneLeavesSeenBlocksOutOfTheSnapshot(t *testing.T) {
	original := NewLead("s", "-p")
	original.ApplyEntry(Entry{Role: RoleAssistant, MessageID: "m1", Blocks: []Block{{Kind: BlockText, Text: "hi"}}})
	if len(original.seenBlocks) == 0 {
		t.Fatal("setup: no block was recorded as seen")
	}

	snapshot := original.Clone()

	if len(snapshot.seenBlocks) != 0 {
		t.Fatalf("clone copied %d seen blocks", len(snapshot.seenBlocks))
	}
}

func TestAgentCloneWithoutMessagesKeepsSummaryStateIsolated(t *testing.T) {
	original := NewLead("s", "-p")
	original.ApplyEntry(Entry{Role: RoleAssistant, MessageID: "m1", Model: "claude-opus-5-5", Usage: &TokenUsage{Output: 5}})
	original.ApplyEntry(Entry{Role: RoleUser, Blocks: []Block{{Kind: BlockText, Text: "before"}}})

	light := original.CloneWithoutMessages()
	original.Tokens["claude-opus-5-5"] = TokenUsage{Output: 999}
	original.ApplyEntry(Entry{Role: RoleAssistant, MessageID: "m2", Model: "claude-opus-5-5", Usage: &TokenUsage{Output: 1}})

	if len(light.Messages) != 0 {
		t.Fatalf("summary clone carries %d messages", len(light.Messages))
	}
	if got := light.TotalTokens().Output; got != 5 {
		t.Fatalf("summary clone output tokens = %d, want 5", got)
	}
	if light.usageByMessage["m2"] != (messageUsage{}) {
		t.Fatalf("summary clone usage map shared with original: %+v", light.usageByMessage)
	}
}

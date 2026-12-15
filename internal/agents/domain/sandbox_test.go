package domain

import "testing"

func TestInSandboxKeepsIdsApartPerSandbox(t *testing.T) {
	source := Source{Kind: SourceSubagent, ProjectDir: "-work", SessionID: "session-1", AgentID: "agent-1"}

	one, two := source.InSandbox("one"), source.InSandbox("two")

	if one.SessionID == source.SessionID || one.SessionID == two.SessionID || one.AgentID == two.AgentID {
		t.Fatalf("ids are shared between sources: %+v and %+v", one, two)
	}
	if one != source.InSandbox("one") {
		t.Fatal("ids of the same sandbox changed between calls")
	}
}

func TestInSandboxLeavesLeadAgentIDEmpty(t *testing.T) {
	lead := Source{Kind: SourceMain, SessionID: "session-1"}.InSandbox("one")

	if lead.AgentID != "" {
		t.Fatalf("AgentID = %q, want empty", lead.AgentID)
	}
}

func TestNewAgentRecordsKindParentAndSandbox(t *testing.T) {
	lead := NewAgent(Source{Kind: SourceMain, SessionID: "s"}.InSandbox("one"))
	sub := NewAgent(Source{Kind: SourceSubagent, SessionID: "s", AgentID: "agent-1"}.InSandbox("one"))

	if lead.Kind != KindLead || sub.Kind != KindSubagent || sub.ParentID != lead.ID {
		t.Fatalf("lead = %+v, sub = %+v", lead, sub)
	}
	if lead.Sandbox != "one" || sub.Sandbox != "one" {
		t.Fatalf("sandbox = %q and %q, want one", lead.Sandbox, sub.Sandbox)
	}
}

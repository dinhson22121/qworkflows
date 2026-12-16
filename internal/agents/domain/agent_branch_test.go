package domain

import "testing"

func TestDetachedHeadIsNotABranch(t *testing.T) {
	agent := NewLead("s1", "-work-app")

	agent.ApplyEntry(Entry{GitBranch: "HEAD"})
	if agent.Branch != "" {
		t.Errorf("Branch = %q, want empty", agent.Branch)
	}

	agent.ApplyEntry(Entry{GitBranch: "feat/x"})
	agent.ApplyEntry(Entry{})
	if agent.Branch != "feat/x" {
		t.Errorf("Branch = %q, want feat/x", agent.Branch)
	}

	agent.ApplyEntry(Entry{GitBranch: "HEAD"})
	if agent.Branch != "" {
		t.Errorf("Branch = %q after a detached checkout, want empty", agent.Branch)
	}
}

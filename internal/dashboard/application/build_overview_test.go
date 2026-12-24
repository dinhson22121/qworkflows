package application

import (
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

type fakeSources []DataSource

func (f fakeSources) Sources() []DataSource {
	out := make([]DataSource, len(f))
	copy(out, f)
	return out
}

func TestBuildOverviewEmptyState(t *testing.T) {
	ov := BuildOverview{
		Agents: fakeAgents{},
		Prices: domain.APIListPrices(),
	}.Execute(testNow)

	if ov.RunningCount != 0 || len(ov.WaitingAgentIDs) != 0 || ov.OverflowAgents != 0 {
		t.Fatalf("counts = %+v, want all zero", ov)
	}
	if len(ov.UnpricedModels) != 0 || len(ov.Desks) != 0 || len(ov.Sources) != 0 || len(ov.Projects) != 0 {
		t.Fatalf("slices should be empty: %+v", ov)
	}
}

func TestBuildOverviewDesksPlacementAndOverflow(t *testing.T) {
	agents := []agentsapp.Summary{
		runningAgent("lead-1", "lead"),
		runningAgent("lead-2", "lead"),
		runningAgent("sub-1", "general-purpose"),
		runningAgent("sub-2", "code-reviewer"),
		runningAgent("sub-3", "security-reviewer"),
		runningAgent("sub-4", "general-purpose"),
		runningAgent("sub-5", "general-purpose"),
	}
	for i := range agents {
		if i < 2 {
			agents[i].Kind = agentsapp.KindLead
		} else {
			agents[i].Kind = agentsapp.KindSubagent
		}
	}
	agents[0].Activity = Activity{Kind: agentsapp.ActivityWaiting}

	ov := BuildOverview{Agents: fakeAgents{agents: agents}, Prices: domain.APIListPrices()}.Execute(testNow)

	if ov.RunningCount != 7 || ov.LeadCount != 2 || ov.SubagentCount != 5 || len(ov.WaitingAgentIDs) != 1 || ov.WaitingAgentIDs[0] != "lead-1" {
		t.Fatalf("counts = running:%d leads:%d subs:%d waiting:%v", ov.RunningCount, ov.LeadCount, ov.SubagentCount, ov.WaitingAgentIDs)
	}
	if len(ov.Desks) != 6 || ov.OverflowAgents != 1 {
		t.Fatalf("desks=%d overflow=%d, want 6 and 1", len(ov.Desks), ov.OverflowAgents)
	}
	if ov.Desks[0].Zone != zoneLeadStudio || !ov.Desks[0].IsLead || ov.Desks[1].Zone != zoneLeadStudio || !ov.Desks[1].IsLead {
		t.Fatalf("first two desks must be leads in studio: %+v", ov.Desks[:2])
	}
	if ov.Desks[2].Zone != zoneSubagentBay || ov.Desks[2].IsLead {
		t.Fatalf("desk 2 must be subagent bay: %+v", ov.Desks[2])
	}
}

func TestBuildOverviewUnpricedModelsSourcesAndProjects(t *testing.T) {
	a1 := runningAgent("lead-a", "lead")
	a1.Kind = agentsapp.KindLead
	a1.Project = "alpha"
	a1.Model = "gemini-4-neon"
	a1.Usage = map[agentsdomain.UsageRate]agentsdomain.TokenUsage{{Model: "gemini-4-neon"}: {Output: 1}}
	a1.Tool = agentsapp.ToolAgy
	a1.LastActivity = testNow.Add(-2 * time.Minute)

	a2 := finishedAgent(runningAgent("sub-a", "general-purpose"), testNow.Add(-1*time.Minute))
	a2.Kind = agentsapp.KindSubagent
	a2.Project = "alpha"
	a2.Model = "claude-opus-4-6"
	a2.Tool = agentsapp.ToolClaudeCode

	a3 := finishedAgent(runningAgent("lead-b", "lead"), testNow.Add(-10*time.Minute))
	a3.Kind = agentsapp.KindLead
	a3.Project = "beta"
	a3.Model = "custom-model-x"
	a3.Usage = map[agentsdomain.UsageRate]agentsdomain.TokenUsage{{Model: "custom-model-x"}: {Output: 1}}
	a3.Tool = agentsapp.ToolClaudeCode
	a3.Sandbox = "box-1"

	sources := fakeSources{
		{Name: "Claude Code", Kind: SourceKindClaude, Path: "~/.claude/projects", Available: true},
		{Name: "agy", Kind: SourceKindAgy, Path: "~/.gemini/antigravity-cli", Available: true},
		{Name: "box-1", Kind: SourceKindSandbox, Path: "~/.qworkflows/sandboxes/box-1", Available: true},
	}

	ov := BuildOverview{
		Agents:  fakeAgents{agents: []agentsapp.Summary{a1, a2, a3}},
		Prices:  domain.APIListPrices(),
		Sources: sources,
	}.Execute(testNow)

	if len(ov.UnpricedModels) != 2 || ov.UnpricedModels[0] != "custom-model-x" || ov.UnpricedModels[1] != "gemini-4-neon" {
		t.Fatalf("unpriced = %v, want [custom-model-x gemini-4-neon]", ov.UnpricedModels)
	}
	if len(ov.Sources) != 3 {
		t.Fatalf("sources = %+v", ov.Sources)
	}
	if !ov.Sources[0].LastActivity.Equal(a2.LastActivity) || !ov.Sources[1].LastActivity.Equal(a1.LastActivity) || !ov.Sources[2].LastActivity.Equal(a3.LastActivity) {
		t.Fatalf("source last activity mismatch: %+v", ov.Sources)
	}
	if len(ov.Projects) != 2 || ov.Projects[0].Name != "alpha" || ov.Projects[0].LatestLeadID != "lead-a" || ov.Projects[1].Name != "beta" {
		t.Fatalf("projects = %+v", ov.Projects)
	}
}

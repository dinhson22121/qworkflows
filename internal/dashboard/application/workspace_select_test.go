package application

import (
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
)

func TestSelectAgentRules(t *testing.T) {
	leadA := demoLead("lead-alice", agentsdomain.StatusRunning, testNow.Add(-time.Minute))
	leadB := demoLead("lead-demo", agentsdomain.StatusRunning, testNow)
	sub := demoSub("sub-alice", "lead-alice", agentsdomain.StatusRunning, testNow.Add(-time.Minute), testNow)
	tests := []struct {
		name       string
		running    []agentsapp.Summary
		selectedID string
		wantID     string
	}{
		{"matching running id is kept", []agentsapp.Summary{leadA, sub}, "sub-alice", "sub-alice"},
		{"unknown id falls back to first running lead", []agentsapp.Summary{sub, leadA, leadB}, "missing", "lead-alice"},
		{"empty id falls back to first running lead", []agentsapp.Summary{sub, leadB}, "", "lead-demo"},
		{"no running lead falls back to first running agent", []agentsapp.Summary{sub}, "", "sub-alice"},
		{"no running agents selects nothing", nil, "lead-alice", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := selectAgent(tt.running, tt.selectedID)

			if got.ID != tt.wantID {
				t.Fatalf("selected = %q, want %q", got.ID, tt.wantID)
			}
		})
	}
}

func TestWorkspaceAgentRowsMarkSelectedAndUseTypeAndTask(t *testing.T) {
	lead := withUsage(demoLead("lead-alice", agentsdomain.StatusRunning, testNow), agentsdomain.FamilyOpus, 7)
	lead.Description = ""
	lead.Branch = "feature/demo"
	sub := withUsage(demoSub("sub-alice", "lead-alice", agentsdomain.StatusRunning, testNow, testNow), agentsdomain.FamilySonnet, 9)
	sub.Description = "write tests"
	tests := []struct {
		name       string
		selectedID string
		wantTypes  []string
		wantTasks  []string
		wantSelect []bool
	}{
		{"lead row uses lead type and branch as task", "lead-alice", []string{"lead", "dev-agent"}, []string{"feature/demo", "write tests"}, []bool{true, false}},
		{"subagent row marked when selected", "sub-alice", []string{"lead", "dev-agent"}, []string{"feature/demo", "write tests"}, []bool{false, true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows := workspaceAgents([]agentsapp.Summary{lead, sub}, tt.selectedID)

			for index, row := range rows {
				if row.Type != tt.wantTypes[index] || row.Task != tt.wantTasks[index] || row.Selected != tt.wantSelect[index] {
					t.Errorf("row %d = %+v", index, row)
				}
			}
			if rows[0].Tokens != 7 || rows[1].Tokens != 9 {
				t.Errorf("token totals = %d, %d; want 7, 9", rows[0].Tokens, rows[1].Tokens)
			}
		})
	}
}

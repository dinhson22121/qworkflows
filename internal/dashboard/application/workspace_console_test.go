package application

import (
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
)

func TestBuildConsoleUsesCurrentActivityTimeAndDetail(t *testing.T) {
	sub := demoSub("sub-a", "lead-a", agentsdomain.StatusRunning, testNow, testNow)
	sub.Activity = agentsapp.Activity{Kind: string(agentsdomain.ActivityTesting), Detail: "go test ./...", Since: testNow.Add(-4 * time.Second)}

	lines := buildConsole([]agentsapp.Summary{sub})

	if len(lines) != 1 || lines[0].Detail != "go test ./..." || !lines[0].At.Equal(testNow.Add(-4*time.Second)) || lines[0].Type != "dev-agent" {
		t.Fatalf("lines = %+v", lines)
	}
}

func TestBuildConsoleKeepsLatestSixInChronologicalOrder(t *testing.T) {
	var running []agentsapp.Summary
	for index := range maxConsoleLines + 2 {
		sub := demoSub("sub-"+string(rune('a'+index)), "lead-a", agentsdomain.StatusRunning, testNow, testNow)
		sub.Activity = agentsapp.Activity{Kind: string(agentsdomain.ActivityReading), Since: testNow.Add(time.Duration(index) * time.Second)}
		running = append(running, sub)
	}

	lines := buildConsole(running)

	if len(lines) != maxConsoleLines || !lines[0].At.Equal(testNow.Add(2*time.Second)) || !lines[5].At.Equal(testNow.Add(7*time.Second)) {
		t.Fatalf("lines = %+v", lines)
	}
}

func TestBuildConsoleFallsBackToLastActivityWithoutSince(t *testing.T) {
	sub := demoSub("sub-a", "lead-a", agentsdomain.StatusRunning, testNow, testNow.Add(-time.Minute))

	lines := buildConsole([]agentsapp.Summary{sub})

	if !lines[0].At.Equal(testNow.Add(-time.Minute)) {
		t.Fatalf("at = %v", lines[0].At)
	}
}

func TestLatestLeadOrAgentPrefersLeadThenAnyAgent(t *testing.T) {
	lead := demoLead("lead-a", agentsdomain.StatusRunning, testNow.Add(-time.Hour))
	sub := demoSub("sub-a", "lead-a", agentsdomain.StatusRunning, testNow, testNow)

	if got := latestLeadOrAgent([]agentsapp.Summary{sub, lead}); got != "lead-a" {
		t.Errorf("with lead = %q", got)
	}
	if got := latestLeadOrAgent([]agentsapp.Summary{sub}); got != "sub-a" {
		t.Errorf("without lead = %q", got)
	}
	if got := latestLeadOrAgent(nil); got != "" {
		t.Errorf("empty = %q", got)
	}
}

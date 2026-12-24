package application

import (
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
)

func withActivity(agent agentsapp.Summary, kind string, since time.Time) agentsapp.Summary {
	agent.Activity = agentsapp.Activity{Kind: kind, Since: since}
	return agent
}

func TestCompanionPriorityWaitingBeatsBusyBeatsWatching(t *testing.T) {
	waiting := withActivity(demoLead("lead-wait", agentsdomain.StatusRunning, testNow), agentsapp.ActivityWaiting, testNow)
	busy := withActivity(demoSub("sub-busy", "lead-wait", agentsdomain.StatusRunning, testNow, testNow), string(agentsdomain.ActivityTesting), testNow)
	thinking := withActivity(demoSub("sub-think", "lead-wait", agentsdomain.StatusRunning, testNow, testNow), agentsapp.ActivityThinking, testNow)
	tests := []struct {
		name    string
		running []agentsapp.Summary
		want    CompanionState
		agent   string
	}{
		{"waiting lead needs you", []agentsapp.Summary{busy, waiting}, CompanionNeeds, "lead-wait"},
		{"executing agent is busy", []agentsapp.Summary{thinking, busy}, CompanionBusy, "sub-busy"},
		{"only thinking agents watch", []agentsapp.Summary{thinking}, CompanionWatching, "sub-think"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildCompanion(tt.running, tt.running, testNow)

			if got.State != tt.want || got.Agent.ID != tt.agent {
				t.Fatalf("companion = %+v, want state %q agent %q", got, tt.want, tt.agent)
			}
		})
	}
}

func TestCompanionFinishedRecentlyWatchesAndOldFinishedRests(t *testing.T) {
	recent := demoSub("sub-done", "lead-a", agentsdomain.StatusFinished, testNow.Add(-time.Hour), testNow.Add(-companionRecentSpan+time.Second))
	old := demoSub("sub-old", "lead-a", agentsdomain.StatusFinished, testNow.Add(-time.Hour), testNow.Add(-companionRecentSpan-time.Second))

	finished := buildCompanion(nil, []agentsapp.Summary{recent}, testNow)
	resting := buildCompanion(nil, []agentsapp.Summary{old}, testNow)

	if finished.State != CompanionWatching || finished.Situation != SituationFinished || finished.Agent.ID != "sub-done" {
		t.Errorf("finished = %+v", finished)
	}
	if resting.State != CompanionResting || resting.Situation != SituationIdle {
		t.Errorf("resting = %+v", resting)
	}
}

func TestCompanionVariantIsDeterministicAndInRange(t *testing.T) {
	first := companionVariant("sub-1", SituationWorking)
	again := companionVariant("sub-1", SituationWorking)

	if first != again || first < 0 || first >= companionVariants {
		t.Fatalf("variant = %d then %d", first, again)
	}
}

func TestCompanionCarriesAgentTypeModelAndFamily(t *testing.T) {
	sub := demoSub("sub-a", "lead-a", agentsdomain.StatusRunning, testNow, testNow)
	sub.Model = "claude-haiku-4-5"
	sub.ModelFamily = agentsdomain.FamilyHaiku

	got := buildCompanion([]agentsapp.Summary{sub}, []agentsapp.Summary{sub}, testNow)

	if got.Agent.Type != "dev-agent" || got.Agent.Model != "claude-haiku-4-5" || got.Agent.Family != agentsdomain.FamilyHaiku {
		t.Fatalf("agent = %+v", got.Agent)
	}
}

func TestCompanionCountsRunningAgentsWatched(t *testing.T) {
	running := []agentsapp.Summary{
		demoLead("lead-a", agentsdomain.StatusRunning, testNow),
		demoLead("lead-b", agentsdomain.StatusRunning, testNow),
	}

	companion := buildCompanion(running, running, testNow)

	if companion.Watching != 2 {
		t.Fatalf("watching = %d, want 2", companion.Watching)
	}
}

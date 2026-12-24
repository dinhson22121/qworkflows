package application

import (
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
)

func TestCompanionReportsTheKindOfWorkOnlyWhileWorking(t *testing.T) {
	busy := withActivity(demoLead("lead-a", agentsdomain.StatusRunning, testNow), string(agentsdomain.ActivityTesting), testNow)
	waiting := withActivity(demoLead("lead-b", agentsdomain.StatusRunning, testNow), agentsapp.ActivityWaiting, testNow)

	if got := buildCompanion([]agentsapp.Summary{busy}, nil, testNow).Work; got != "testing" {
		t.Errorf("working Work = %q, want testing", got)
	}
	if got := buildCompanion([]agentsapp.Summary{waiting}, nil, testNow).Work; got != "" {
		t.Errorf("waiting Work = %q, want empty", got)
	}
}

func TestCompanionReportsOnlyARecentFailure(t *testing.T) {
	tests := []struct {
		name string
		at   time.Time
		want bool
	}{
		{"just now", testNow.Add(-5 * time.Second), true},
		{"older than the window", testNow.Add(-companionFailureSpan - time.Second), false},
		{"never", time.Time{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			agent := demoLead("lead-a", agentsdomain.StatusRunning, testNow)
			agent.LastFailureAt = tt.at

			got := buildCompanion([]agentsapp.Summary{agent}, nil, testNow).FailedAt

			if got.IsZero() == tt.want {
				t.Fatalf("FailedAt = %v, want reported %v", got, tt.want)
			}
		})
	}
}

func TestCompanionTreatsARepliedLeadAsFinishedThenResting(t *testing.T) {
	replied := func(at time.Time) agentsapp.Summary {
		lead := withActivity(demoLead("lead-a", agentsdomain.StatusRunning, testNow), agentsapp.ActivityReplied, at)
		lead.LastActivity = at
		return lead
	}
	thinking := withActivity(demoLead("lead-b", agentsdomain.StatusRunning, testNow), agentsapp.ActivityThinking, testNow)
	thinking.LastActivity = testNow.Add(-time.Minute)
	stale := testNow.Add(-companionRecentSpan - time.Second)
	tests := []struct {
		name      string
		running   []agentsapp.Summary
		state     CompanionState
		situation CompanionSituation
		watching  int
	}{
		{"just replied", []agentsapp.Summary{replied(testNow)}, CompanionWatching, SituationFinished, 0},
		{"replied long ago", []agentsapp.Summary{replied(stale)}, CompanionResting, SituationIdle, 0},
		{"another still works", []agentsapp.Summary{replied(testNow), thinking}, CompanionWatching, SituationWorking, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildCompanion(tt.running, tt.running, testNow)

			if got.State != tt.state || got.Situation != tt.situation {
				t.Fatalf("companion = %q/%q, want %q/%q", got.State, got.Situation, tt.state, tt.situation)
			}
			if got.Watching != tt.watching {
				t.Errorf("Watching = %d, want %d", got.Watching, tt.watching)
			}
			if got.Situation != SituationWorking && got.Work != "" {
				t.Errorf("Work = %q, want empty", got.Work)
			}
		})
	}
}

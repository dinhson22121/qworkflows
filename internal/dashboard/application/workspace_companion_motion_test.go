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

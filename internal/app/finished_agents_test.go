package app

import (
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
)

var leadStopTime = time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)

type fixedLister []agentsapp.Summary

func (l fixedLister) Execute(time.Time) []agentsapp.Summary { return l }

func stoppedLeadsOf(id string) map[string]time.Time {
	return map[string]time.Time{id: leadStopTime}
}

func runningSummary(id, parentID string, lastActivity time.Time) agentsapp.Summary {
	return agentsapp.Summary{
		ID:           id,
		ParentID:     parentID,
		Status:       agentsapp.StatusRunning,
		Activity:     agentsapp.Activity{Kind: string(agentsdomain.ActivityThinking), Since: lastActivity},
		FirstSeen:    leadStopTime.Add(-time.Hour),
		LastActivity: lastActivity,
		Duration:     time.Hour,
	}
}

func TestFinishStoppedLeadsFinishesWhatTheStoppedLeadLeftBehind(t *testing.T) {
	tests := []struct {
		name       string
		summary    agentsapp.Summary
		wantStatus string
	}{
		{
			name:       "stopped lead with no later activity finishes",
			summary:    runningSummary("lead-1", "", leadStopTime.Add(-time.Minute)),
			wantStatus: agentsapp.StatusFinished,
		},
		{
			name:       "activity exactly at the grace limit still finishes",
			summary:    runningSummary("lead-1", "", leadStopTime.Add(stoppedLeadGrace)),
			wantStatus: agentsapp.StatusFinished,
		},
		{
			name:       "stopped lead active after the grace stays running",
			summary:    runningSummary("lead-1", "", leadStopTime.Add(stoppedLeadGrace+time.Second)),
			wantStatus: agentsapp.StatusRunning,
		},
		{
			name:       "subagent of a stopped lead finishes",
			summary:    runningSummary("sub-1", "lead-1", leadStopTime.Add(-2*time.Minute)),
			wantStatus: agentsapp.StatusFinished,
		},
		{
			name:       "subagent of a stopped lead active later stays running",
			summary:    runningSummary("sub-1", "lead-1", leadStopTime.Add(time.Minute)),
			wantStatus: agentsapp.StatusRunning,
		},
		{
			name:       "running agent of a live lead is unchanged",
			summary:    runningSummary("other", "", leadStopTime.Add(-time.Minute)),
			wantStatus: agentsapp.StatusRunning,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := finishStoppedLeads([]agentsapp.Summary{tt.summary}, stoppedLeadsOf("lead-1"))[0]

			if got.Status != tt.wantStatus {
				t.Fatalf("status = %s, want %s", got.Status, tt.wantStatus)
			}
		})
	}
}

func TestFinishedLeadShowsNoThinkingAndStopsCountingDuration(t *testing.T) {
	lead := runningSummary("lead-1", "", leadStopTime.Add(-time.Minute))

	got := finishStoppedLeads([]agentsapp.Summary{lead}, stoppedLeadsOf("lead-1"))[0]

	if got.Activity.Kind != string(agentsdomain.ActivityReplied) {
		t.Fatalf("activity = %s, want replied", got.Activity.Kind)
	}
	if want := 59 * time.Minute; got.Duration != want {
		t.Fatalf("duration = %s, want %s", got.Duration, want)
	}
}

func TestFinishedAgentsAppliesStoppedSourceBoundLate(t *testing.T) {
	list := fixedLister{runningSummary("lead-1", "", leadStopTime.Add(-time.Minute))}
	decorated := &finishedAgents{list: list}

	if got := decorated.Execute(leadStopTime)[0].Status; got != agentsapp.StatusRunning {
		t.Fatalf("before the source is bound status = %s, want running", got)
	}
	decorated.stopped = func() map[string]time.Time { return stoppedLeadsOf("lead-1") }
	if got := decorated.Execute(leadStopTime)[0].Status; got != agentsapp.StatusFinished {
		t.Fatalf("after binding status = %s, want finished", got)
	}
}

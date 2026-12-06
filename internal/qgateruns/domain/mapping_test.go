package domain_test

import (
	"reflect"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/qgateruns/domain"
)

const (
	sampleRunID     int64 = 61
	sampleTicket          = "TM-17"
	sampleRepo            = "thiepmoi"
	sampleCommit          = "1d0ff14"
	sampleBranch          = "TM-17-x"
	sampleModel           = "claude-opus-5-5"
	sampleCostUSD         = 0.32
	sampleErrorText       = "reviewer timed out"
)

func TestMapRunStepsAndCurrentStepByStatus(t *testing.T) {
	tests := []struct {
		name        string
		status      string
		wantStates  []domain.StepState
		wantCurrent string
		wantFailed  bool
	}{
		{
			name:        "passed run marks every step done and current is gate",
			status:      domain.StatusPassed,
			wantStates:  []domain.StepState{domain.StateDone, domain.StateDone, domain.StateDone, domain.StateDone},
			wantCurrent: domain.StepGate,
			wantFailed:  false,
		},
		{
			name:        "failed run marks gate failed after earlier steps are done",
			status:      domain.StatusFailed,
			wantStates:  []domain.StepState{domain.StateDone, domain.StateDone, domain.StateDone, domain.StateFailed},
			wantCurrent: domain.StepGate,
			wantFailed:  true,
		},
		{
			name:        "error run marks test failed and leaves review and gate todo",
			status:      domain.StatusError,
			wantStates:  []domain.StepState{domain.StateDone, domain.StateFailed, domain.StateTodo, domain.StateTodo},
			wantCurrent: domain.StepTest,
			wantFailed:  true,
		},
		{
			name:        "running status marks prepare as now",
			status:      "running",
			wantStates:  []domain.StepState{domain.StateNow, domain.StateTodo, domain.StateTodo, domain.StateTodo},
			wantCurrent: domain.StepPrepare,
			wantFailed:  false,
		},
		{
			name:        "empty status is treated as in progress",
			status:      "",
			wantStates:  []domain.StepState{domain.StateNow, domain.StateTodo, domain.StateTodo, domain.StateTodo},
			wantCurrent: domain.StepPrepare,
			wantFailed:  false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			item := domain.MapRun(domain.Run{ID: sampleRunID, Status: tt.status})

			gotStates := make([]domain.StepState, len(item.Steps))
			for i, step := range item.Steps {
				gotStates[i] = step.State
			}
			if !reflect.DeepEqual(gotStates, tt.wantStates) {
				t.Errorf("step states = %v, want %v", gotStates, tt.wantStates)
			}
			if item.CurrentStep != tt.wantCurrent {
				t.Errorf("CurrentStep = %q, want %q", item.CurrentStep, tt.wantCurrent)
			}
			if item.Failed != tt.wantFailed {
				t.Errorf("Failed = %v, want %v", item.Failed, tt.wantFailed)
			}
		})
	}
}

func TestMapRunUsesStepNamesInOrder(t *testing.T) {
	item := domain.MapRun(domain.Run{Status: domain.StatusPassed})

	gotNames := make([]string, len(item.Steps))
	for i, step := range item.Steps {
		gotNames[i] = step.Name
	}
	if !reflect.DeepEqual(gotNames, domain.Steps) {
		t.Errorf("step names = %v, want %v", gotNames, domain.Steps)
	}
}

func TestMapRunCopiesRunFieldsIntoWorkItem(t *testing.T) {
	run := domain.Run{
		ID:        sampleRunID,
		RepoName:  sampleRepo,
		Branch:    sampleBranch,
		TicketKey: sampleTicket,
		Commit:    sampleCommit,
		Status:    domain.StatusError,
		Error:     sampleErrorText,
		CostUSD:   sampleCostUSD,
		Model:     sampleModel,
	}

	item := domain.MapRun(run)

	if item.ID != sampleRunID {
		t.Errorf("ID = %d, want %d", item.ID, sampleRunID)
	}
	if item.Repo != sampleRepo || item.Branch != sampleBranch || item.Commit != sampleCommit {
		t.Errorf("repo/branch/commit = %q/%q/%q", item.Repo, item.Branch, item.Commit)
	}
	if item.Status != domain.StatusError {
		t.Errorf("Status = %q, want %q", item.Status, domain.StatusError)
	}
	if item.Error != sampleErrorText {
		t.Errorf("Error = %q, want %q", item.Error, sampleErrorText)
	}
	if item.CostUSD != sampleCostUSD || item.Model != sampleModel {
		t.Errorf("cost/model = %v/%q", item.CostUSD, item.Model)
	}
	if item.Source != domain.SourceQgate {
		t.Errorf("Source = %q, want %q", item.Source, domain.SourceQgate)
	}
}

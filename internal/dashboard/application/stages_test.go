package application

import (
	"testing"
	"time"

	qgatedomain "github.com/dinhson22121/qworkflows/internal/qgateruns/domain"
)

func stateOf(stages []Stage, key string) StageState {
	for _, stage := range stages {
		if stage.Key == key {
			return stage.State
		}
	}
	return ""
}

func TestCodeStageDoneWhenPullRequestOrMerged(t *testing.T) {
	tests := []struct {
		name   string
		status BranchStatus
		want   StageState
	}{
		{name: "no pull request", status: BranchStatus{}, want: StageNow},
		{name: "open pull request", status: BranchStatus{PRNumber: 3}, want: StageDone},
		{name: "merged without number", status: BranchStatus{Merged: true}, want: StageDone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := codeStage(tt.status); got != tt.want {
				t.Errorf("codeStage() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCIStageMatrix(t *testing.T) {
	tests := []struct {
		ci   CIState
		want StageState
	}{
		{ci: CIPassing, want: StageDone},
		{ci: CIFailing, want: StageFailed},
		{ci: CIPending, want: StageNow},
		{ci: CISkipped, want: StageSkipped},
		{ci: CIUnknown, want: StageTodo},
		{ci: "", want: StageTodo},
	}
	for _, tt := range tests {
		t.Run(string(tt.ci), func(t *testing.T) {
			if got := ciStage(tt.ci); got != tt.want {
				t.Errorf("ciStage(%q) = %q, want %q", tt.ci, got, tt.want)
			}
		})
	}
}

func TestQgateStageUsesNewestMatchingItem(t *testing.T) {
	older := qgateRun(1, "TM-7-x", "TM-7", qgatedomain.StatusFailed, testNow.Add(-time.Hour))
	newer := qgateRun(2, "TM-7-x", "TM-7", qgatedomain.StatusPassed, testNow)
	other := qgateRun(3, "TM-8-x", "TM-8", qgatedomain.StatusError, testNow.Add(time.Hour))
	items := []qgatedomain.WorkItem{older, newer, other}

	if got := qgateStage("tm-7", items); got != StageDone {
		t.Errorf("qgateStage(tm-7) = %q, want done (newest passed, case-insensitive)", got)
	}
}

func TestQgateStageMatrix(t *testing.T) {
	running := qgateRun(1, "TM-9-x", "TM-9", "running", testNow)
	failed := qgateRun(2, "TM-9-x", "TM-9", qgatedomain.StatusFailed, testNow)
	tests := []struct {
		name      string
		ticketKey string
		items     []qgatedomain.WorkItem
		want      StageState
	}{
		{name: "no ticket key", ticketKey: "", items: []qgatedomain.WorkItem{running}, want: StageTodo},
		{name: "no matching item", ticketKey: "TM-1", items: []qgatedomain.WorkItem{running}, want: StageTodo},
		{name: "in progress", ticketKey: "TM-9", items: []qgatedomain.WorkItem{running}, want: StageNow},
		{name: "failed", ticketKey: "TM-9", items: []qgatedomain.WorkItem{failed}, want: StageFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := qgateStage(tt.ticketKey, tt.items); got != tt.want {
				t.Errorf("qgateStage() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestMergeStageAndStagesForOrder(t *testing.T) {
	status := BranchStatus{PRNumber: 4, CI: CIPassing, Merged: false}

	stages := stagesFor("", status, nil)

	wantKeys := []string{stageCode, stageCI, stageQgate, stageMerge}
	for index, key := range wantKeys {
		if stages[index].Key != key {
			t.Errorf("stage %d key = %q, want %q", index, stages[index].Key, key)
		}
	}
	if stateOf(stages, stageMerge) != StageTodo || stateOf(stages, stageQgate) != StageTodo {
		t.Errorf("stages = %+v", stages)
	}
	if mergeStage(true) != StageDone {
		t.Errorf("mergeStage(true) want done")
	}
}

package application

import "testing"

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

func TestMergeStageAndStagesForOrder(t *testing.T) {
	status := BranchStatus{PRNumber: 4, CI: CIPassing, Merged: false}

	stages := stagesFor(status)

	wantKeys := []string{stageCode, stageCI, stageMerge}
	if len(stages) != len(wantKeys) {
		t.Fatalf("stages = %+v, want keys %v", stages, wantKeys)
	}
	for index, key := range wantKeys {
		if stages[index].Key != key {
			t.Errorf("stage %d key = %q, want %q", index, stages[index].Key, key)
		}
	}
	if stateOf(stages, stageMerge) != StageTodo {
		t.Errorf("stages = %+v", stages)
	}
	if mergeStage(true) != StageDone {
		t.Errorf("mergeStage(true) want done")
	}
}

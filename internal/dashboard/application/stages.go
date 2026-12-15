package application

const (
	stageCode  = "code"
	stageCI    = "ci"
	stageMerge = "merge"
)

func stagesFor(status BranchStatus) []Stage {
	return []Stage{
		{Key: stageCode, State: codeStage(status)},
		{Key: stageCI, State: ciStage(status.CI)},
		{Key: stageMerge, State: mergeStage(status.Merged)},
	}
}

func codeStage(status BranchStatus) StageState {
	if status.PRNumber > 0 || status.Merged {
		return StageDone
	}
	return StageNow
}

func ciStage(ci CIState) StageState {
	switch ci {
	case CIPassing:
		return StageDone
	case CIFailing:
		return StageFailed
	case CIPending:
		return StageNow
	case CISkipped:
		return StageSkipped
	default:
		return StageTodo
	}
}

func mergeStage(merged bool) StageState {
	if merged {
		return StageDone
	}
	return StageTodo
}

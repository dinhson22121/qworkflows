package application

import (
	"strings"

	qgatedomain "github.com/dinhson22121/qworkflows/internal/qgateruns/domain"
)

const (
	stageCode  = "code"
	stageCI    = "ci"
	stageQgate = "qgate"
	stageMerge = "merge"
)

func stagesFor(ticketKey string, status BranchStatus, items []qgatedomain.WorkItem) []Stage {
	return []Stage{
		{Key: stageCode, State: codeStage(status)},
		{Key: stageCI, State: ciStage(status.CI)},
		{Key: stageQgate, State: qgateStage(ticketKey, items)},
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

func qgateStage(ticketKey string, items []qgatedomain.WorkItem) StageState {
	item, found := newestItemFor(ticketKey, items)
	switch {
	case !found:
		return StageTodo
	case item.Failed:
		return StageFailed
	case qgatedomain.IsFinalStatus(item.Status):
		return StageDone
	default:
		return StageNow
	}
}

func newestItemFor(ticketKey string, items []qgatedomain.WorkItem) (qgatedomain.WorkItem, bool) {
	var newest qgatedomain.WorkItem
	found := false
	for _, item := range items {
		if ticketKey == "" || !strings.EqualFold(item.Key, ticketKey) {
			continue
		}
		if !found || item.CreatedAt.After(newest.CreatedAt) {
			newest = item
			found = true
		}
	}
	return newest, found
}

func mergeStage(merged bool) StageState {
	if merged {
		return StageDone
	}
	return StageTodo
}

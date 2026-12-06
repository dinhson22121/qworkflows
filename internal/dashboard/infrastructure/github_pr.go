package infrastructure

import (
	"encoding/json"
	"slices"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
)

const (
	prViewFields   = "number,state,statusCheckRollup"
	stateMerged    = "MERGED"
	checkCompleted = "COMPLETED"
	checkSuccess   = "SUCCESS"
)

var (
	passingConclusions = map[string]bool{"SUCCESS": true, "NEUTRAL": true, "SKIPPED": true}
	failingStates      = map[string]bool{"FAILURE": true, "ERROR": true}
)

type pullRequest struct {
	Number            int         `json:"number"`
	State             string      `json:"state"`
	StatusCheckRollup []checkItem `json:"statusCheckRollup"`
}

type checkItem struct {
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	State      string `json:"state"`
}

func parsePullRequest(out []byte) (pullRequest, error) {
	var pr pullRequest
	err := json.Unmarshal(out, &pr)
	return pr, err
}

func ciFromChecks(items []checkItem) application.CIState {
	switch {
	case len(items) == 0:
		return application.CIUnknown
	case slices.ContainsFunc(items, isFailingCheck):
		return application.CIFailing
	case slices.ContainsFunc(items, isPendingCheck):
		return application.CIPending
	default:
		return application.CIPassing
	}
}

func isFailingCheck(item checkItem) bool {
	completedWithoutPass := item.Status == checkCompleted && !passingConclusions[item.Conclusion]
	return completedWithoutPass || failingStates[item.State]
}

func isPendingCheck(item checkItem) bool {
	return item.Status != checkCompleted && item.State != checkSuccess
}

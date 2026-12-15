package application

import "github.com/dinhson22121/qworkflows/internal/qgateruns/domain"

type (
	WorkItem = domain.WorkItem
	Step     = domain.Step
)

const (
	StepPrepare = domain.StepPrepare
	StepTest    = domain.StepTest
	StepReview  = domain.StepReview
	StepGate    = domain.StepGate
)

func IsFinalStatus(status string) bool {
	return domain.IsFinalStatus(status)
}

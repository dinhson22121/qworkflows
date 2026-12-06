package domain

const (
	StepPrepare = "Chuẩn bị"
	StepTest    = "Test"
	StepReview  = "Review"
	StepGate    = "Gate"
)

var Steps = []string{StepPrepare, StepTest, StepReview, StepGate}

type StepState string

const (
	StateDone   StepState = "done"
	StateNow    StepState = "now"
	StateTodo   StepState = "todo"
	StateFailed StepState = "failed"
)

type Step struct {
	Name  string
	State StepState
}

package domain

type runPlan struct {
	states  []StepState
	current string
	failed  bool
}

func MapRun(r Run) WorkItem {
	plan := planFor(r.Status)
	return WorkItem{
		ID:          r.ID,
		Key:         workItemKey(r),
		Title:       workItemTitle(r),
		Repo:        r.RepoName,
		Branch:      r.Branch,
		Commit:      r.Commit,
		Status:      r.Status,
		Steps:       stepsFor(plan.states),
		CurrentStep: plan.current,
		Failed:      plan.failed,
		Error:       r.Error,
		CostUSD:     r.CostUSD,
		Model:       r.Model,
		CreatedAt:   r.CreatedAt,
		Source:      SourceQgate,
	}
}

func planFor(status string) runPlan {
	switch status {
	case StatusPassed:
		return runPlan{
			states:  []StepState{StateDone, StateDone, StateDone, StateDone},
			current: StepGate,
		}
	case StatusFailed:
		return runPlan{
			states:  []StepState{StateDone, StateDone, StateDone, StateFailed},
			current: StepGate,
			failed:  true,
		}
	case StatusError:
		return runPlan{
			states:  []StepState{StateDone, StateFailed, StateTodo, StateTodo},
			current: StepTest,
			failed:  true,
		}
	default:
		return runPlan{
			states:  []StepState{StateNow, StateTodo, StateTodo, StateTodo},
			current: StepPrepare,
		}
	}
}

func stepsFor(states []StepState) []Step {
	steps := make([]Step, len(Steps))
	for i, name := range Steps {
		steps[i] = Step{Name: name, State: states[i]}
	}
	return steps
}

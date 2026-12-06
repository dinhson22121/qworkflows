package application

import (
	"slices"
	"strings"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

const runningStatus = string(domain.StatusRunning)

type ListAgents struct {
	Repo     AgentRepository
	Resolver domain.TeamResolver
}

func (uc ListAgents) Execute(now time.Time) []Summary {
	agents := uc.Repo.List()
	summaries := make([]Summary, 0, len(agents))
	for _, agent := range agents {
		summaries = append(summaries, Summarize(agent, uc.Resolver, now))
	}
	slices.SortFunc(summaries, compareSummaries)
	return summaries
}

func compareSummaries(a, b Summary) int {
	runningA, runningB := a.Status == runningStatus, b.Status == runningStatus
	if runningA != runningB {
		return boolOrder(runningA)
	}
	if byActivity := b.LastActivity.Compare(a.LastActivity); byActivity != 0 {
		return byActivity
	}
	return strings.Compare(a.ID, b.ID)
}

func boolOrder(runningFirst bool) int {
	if runningFirst {
		return -1
	}
	return 1
}

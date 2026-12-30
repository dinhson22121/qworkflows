package app

import (
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
)

const stoppedLeadGrace = 5 * time.Second

type agentLister interface {
	Execute(now time.Time) []agentsapp.Summary
}

type finishedAgents struct {
	list    agentLister
	stopped func() map[string]time.Time
}

func (f *finishedAgents) Execute(now time.Time) []agentsapp.Summary {
	summaries := f.list.Execute(now)
	if f.stopped == nil {
		return summaries
	}
	return finishStoppedLeads(summaries, f.stopped())
}

func finishStoppedLeads(summaries []agentsapp.Summary, stopped map[string]time.Time) []agentsapp.Summary {
	if len(stopped) == 0 {
		return summaries
	}
	out := make([]agentsapp.Summary, 0, len(summaries))
	for _, s := range summaries {
		out = append(out, finishIfStopped(s, stopped))
	}
	return out
}

func finishIfStopped(s agentsapp.Summary, stopped map[string]time.Time) agentsapp.Summary {
	stoppedAt, ok := stopTimeOf(s, stopped)
	if !ok || s.LastActivity.After(stoppedAt.Add(stoppedLeadGrace)) {
		return s
	}
	if s.Status == agentsapp.StatusRunning {
		s.Duration = max(s.LastActivity.Sub(s.FirstSeen), 0)
	}
	s.Status = agentsapp.StatusFinished
	s.Activity = agentsapp.Activity{Kind: string(agentsdomain.ActivityReplied), Since: s.LastActivity}
	return s
}

func stopTimeOf(s agentsapp.Summary, stopped map[string]time.Time) (time.Time, bool) {
	if at, ok := stopped[s.ID]; ok {
		return at, true
	}
	at, ok := stopped[s.ParentID]
	return at, ok
}

package application

import (
	"slices"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

type Focus struct {
	Activity  Activity
	Found     bool
	Running   bool
	Feed      []FeedEntry
	Console   []ConsoleLine
	Delegated []DelegatedWork
}

type DelegatedWork struct {
	ID      string
	Type    string
	Text    string
	Running bool
}

func (w Workspace) Focus(agentID string, now time.Time) Focus {
	index := slices.IndexFunc(w.Recent, func(agent agentsapp.Summary) bool { return agent.ID == agentID })
	if agentID == "" || index < 0 {
		return Focus{}
	}
	chosen := w.Recent[index]
	family := filterAgents(w.Recent, func(agent agentsapp.Summary) bool {
		return agent.ID == agentID || agent.ParentID == agentID
	})
	return Focus{
		Activity:  chosen.Activity,
		Found:     true,
		Running:   isRunning(chosen),
		Feed:      buildFeed(family, now),
		Console:   buildConsole(filterAgents(family, isRunning)),
		Delegated: delegatedWork(family, agentID),
	}
}

func delegatedWork(family []agentsapp.Summary, parentID string) []DelegatedWork {
	children := filterAgents(family, func(agent agentsapp.Summary) bool { return agent.ParentID == parentID })
	slices.SortStableFunc(children, compareByRelevance)
	work := make([]DelegatedWork, 0, len(children))
	for _, child := range children[:min(len(children), maxFeedEntries)] {
		work = append(work, DelegatedWork{ID: child.ID, Type: agentType(child), Text: agentTask(child), Running: isRunning(child)})
	}
	return work
}

package application

import (
	"hash/fnv"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

type CompanionState string

const (
	CompanionWatching CompanionState = "watching"
	CompanionBusy     CompanionState = "busy"
	CompanionNeeds    CompanionState = "needs"
	CompanionResting  CompanionState = "resting"
)

type CompanionSituation string

const (
	SituationWaiting  CompanionSituation = "waiting"
	SituationWorking  CompanionSituation = "working"
	SituationFinished CompanionSituation = "finished"
	SituationIdle     CompanionSituation = "idle"
)

type Companion struct {
	State     CompanionState
	Situation CompanionSituation
	Variant   int
	Watching  int
	Agent     WorkspaceAgent
	Work      string
	FailedAt  time.Time
}

func buildCompanion(running, all []agentsapp.Summary, now time.Time) Companion {
	companion := pickCompanion(running, all, now)
	companion.Watching = len(filterAgents(running, isAtWork))
	companion.FailedAt = recentFailure(companion.FailedAt, now)
	if companion.Situation == SituationWorking {
		companion.Work = companion.Agent.Activity.Kind
	}
	return companion
}

func pickCompanion(running, all []agentsapp.Summary, now time.Time) Companion {
	cutoff := now.Add(-companionRecentSpan)
	recent := func(agent agentsapp.Summary) bool { return !agent.LastActivity.Before(cutoff) }
	finished := append(filterAgents(all, func(agent agentsapp.Summary) bool {
		return isFinished(agent) && recent(agent)
	}), filterAgents(running, func(agent agentsapp.Summary) bool {
		return hasReplied(agent) && recent(agent)
	})...)
	if agent, ok := latestAgent(running, isWaitingAgent); ok {
		return companionFor(CompanionNeeds, SituationWaiting, agent)
	}
	if agent, ok := latestAgent(running, isExecutingAgent); ok {
		return companionFor(CompanionBusy, SituationWorking, agent)
	}
	if agent, ok := latestAgent(running, isAtWork); ok {
		return companionFor(CompanionWatching, SituationWorking, agent)
	}
	if agent, ok := latestAgent(finished, func(agentsapp.Summary) bool { return true }); ok {
		return companionFor(CompanionWatching, SituationFinished, agent)
	}
	return companionFor(CompanionResting, SituationIdle, agentsapp.Summary{})
}

func recentFailure(at, now time.Time) time.Time {
	if at.IsZero() || now.Sub(at) > companionFailureSpan {
		return time.Time{}
	}
	return at
}

func companionFor(state CompanionState, situation CompanionSituation, agent agentsapp.Summary) Companion {
	return Companion{
		State:     state,
		Situation: situation,
		FailedAt:  agent.LastFailureAt,
		Variant:   companionVariant(agent.ID, situation),
		Agent: WorkspaceAgent{
			ID:       agent.ID,
			Activity: agent.Activity,
			Type:     agentType(agent),
			Family:   agent.ModelFamily,
			Model:    agent.Model,
		},
	}
}

func companionVariant(id string, situation CompanionSituation) int {
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(id + "|" + string(situation)))
	return int(hash.Sum32() % companionVariants)
}

func latestAgent(agents []agentsapp.Summary, keep func(agentsapp.Summary) bool) (agentsapp.Summary, bool) {
	var best agentsapp.Summary
	found := false
	for _, agent := range agents {
		if !keep(agent) {
			continue
		}
		if !found || agent.LastActivity.After(best.LastActivity) {
			best = agent
			found = true
		}
	}
	return best, found
}

func isWaitingAgent(agent agentsapp.Summary) bool {
	return agent.Activity.Kind == agentsapp.ActivityWaiting
}

func hasReplied(agent agentsapp.Summary) bool {
	return agent.Activity.Kind == agentsapp.ActivityReplied
}

func isAtWork(agent agentsapp.Summary) bool {
	return !hasReplied(agent)
}

func isExecutingAgent(agent agentsapp.Summary) bool {
	switch agent.Activity.Kind {
	case agentsapp.ActivityThinking, agentsapp.ActivityReplied, agentsapp.ActivityWaiting, "":
		return false
	}
	return true
}

package application

import (
	"cmp"
	"slices"
	"strings"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

const (
	maxAgentCards = 6
	recentCardAge = time.Hour
)

const (
	rankAtWork = iota
	rankIdle
	rankFinished
)

func hasReplied(agent agentsapp.Summary) bool {
	return agent.Activity.Kind == agentsapp.ActivityReplied
}

func cardRank(agent agentsapp.Summary) int {
	switch {
	case !isRunning(agent):
		return rankFinished
	case hasReplied(agent):
		return rankIdle
	}
	return rankAtWork
}

func compareCards(a, b agentsapp.Summary) int {
	if order := cmp.Compare(cardRank(a), cardRank(b)); order != 0 {
		return order
	}
	if cardRank(a) == rankAtWork {
		return cmp.Or(a.FirstSeen.Compare(b.FirstSeen), strings.Compare(a.ID, b.ID))
	}
	return cmp.Or(b.LastActivity.Compare(a.LastActivity), strings.Compare(a.ID, b.ID))
}

func (b BuildOverview) fillAgents(overview *Overview, all []agentsapp.Summary, now time.Time) {
	cutoff := now.Add(-recentCardAge)
	shown := filterAgents(all, func(agent agentsapp.Summary) bool {
		return isRunning(agent) || !agent.LastActivity.Before(cutoff)
	})
	slices.SortStableFunc(shown, compareCards)
	for _, agent := range shown {
		if cardRank(agent) != rankAtWork {
			continue
		}
		overview.WorkingCount++
		if agent.Activity.Kind == agentsapp.ActivityWaiting {
			overview.Waiting = append(overview.Waiting, agent.ID)
		}
		if ticket := historyAgentTicket(agent); ticket != "" && !slices.Contains(overview.Tickets, ticket) {
			overview.Tickets = append(overview.Tickets, ticket)
		}
	}
	overview.More = max(len(shown)-maxAgentCards, 0)
	for _, agent := range shown[:min(len(shown), maxAgentCards)] {
		overview.Working = append(overview.Working, b.agentCard(agent))
	}
}

func (b BuildOverview) agentCard(agent agentsapp.Summary) AgentCard {
	return AgentCard{
		UsageTally:   BuildUsage{Prices: b.Prices}.tallyRates(agent.Usage),
		ID:           agent.ID,
		Type:         agentType(agent),
		Model:        agent.Model,
		Family:       agent.ModelFamily,
		Task:         agentTask(agent),
		Project:      agent.Project,
		Running:      isRunning(agent),
		Activity:     agent.Activity,
		FirstSeen:    agent.FirstSeen,
		LastActivity: agent.LastActivity,
	}
}

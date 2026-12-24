package application

import (
	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

func buildWorkspaceKPIs(running []agentsapp.Summary, today []agentsapp.Summary, models []ModelUsage) WorkspaceKPIs {
	leads, subagents := countKinds(running)
	family, percent := dominantFamily(models)
	return WorkspaceKPIs{
		RunningAgents: len(running),
		Leads:         leads,
		Subagents:     subagents,
		TokensToday:   sumTokens(today),
		TopFamily:     family,
		TopPercent:    percent,
	}
}

func sumTokens(agents []agentsapp.Summary) int64 {
	var total int64
	for _, agent := range agents {
		total += agent.Tokens.Total()
	}
	return total
}

func countKinds(agents []agentsapp.Summary) (leads, subagents int) {
	for _, agent := range agents {
		if agent.Kind == agentsapp.KindLead {
			leads++
		} else {
			subagents++
		}
	}
	return leads, subagents
}

func dominantFamily(models []ModelUsage) (string, int) {
	if len(models) == 0 {
		return "", 0
	}
	top := models[0]
	for _, m := range models[1:] {
		if m.Tokens > top.Tokens {
			top = m
		}
	}
	return top.Family, top.Percent
}

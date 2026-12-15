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

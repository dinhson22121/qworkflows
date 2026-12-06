package application

import (
	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	qgatedomain "github.com/dinhson22121/qworkflows/internal/qgateruns/domain"
)

func buildWorkspaceKPIs(running []agentsapp.Summary, inProgress []qgatedomain.WorkItem, today []agentsapp.Summary, models []ModelUsage) WorkspaceKPIs {
	leads, subagents := countKinds(running)
	family, percent := dominantFamily(models)
	return WorkspaceKPIs{
		RunningAgents: len(running) + len(inProgress),
		Leads:         leads,
		Subagents:     subagents,
		QgateRuns:     len(inProgress),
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

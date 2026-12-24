package application

import (
	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

func buildKPIs(overview Overview, running []agentsapp.Summary) KPIs {
	leads, subagents := countKinds(running)
	family, percent := dominantFamily(overview.Models)
	return KPIs{
		RunningAgents:    len(running),
		Leads:            leads,
		Subagents:        subagents,
		WorkInProgress:   len(overview.Rooms),
		WaitingForUser:   countWaiting(running),
		Tokens:           overview.TotalTokens,
		TopFamily:        family,
		TopFamilyPercent: percent,
		Sessions:         leads,
		Projects:         countDistinctProjects(running),
	}
}

func countKinds(agents []agentsapp.Summary) (leads, subagents int) {
	for _, agent := range agents {
		switch agent.Kind {
		case agentsapp.KindLead:
			leads++
		case agentsapp.KindSubagent:
			subagents++
		}
	}
	return leads, subagents
}

func countWaiting(agents []agentsapp.Summary) int {
	return len(filterAgents(agents, func(agent agentsapp.Summary) bool {
		return agent.Activity.Kind == agentsapp.ActivityWaiting
	}))
}

func dominantFamily(models []ModelUsage) (string, int) {
	var top ModelUsage
	for _, model := range models {
		if model.Tokens > top.Tokens {
			top = model
		}
	}
	return top.Family, top.Percent
}

func countDistinctProjects(agents []agentsapp.Summary) int {
	projects := make(map[string]struct{}, len(agents))
	for _, agent := range agents {
		projects[agent.Project] = struct{}{}
	}
	return len(projects)
}

package application

import (
	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

func usageToday(agents []agentsapp.Summary) []agentsapp.Summary {
	return usageInWindow(agents, func(a agentsapp.Summary) map[agentsapp.UsageRate]agentsapp.TokenUsage {
		return a.UsageToday
	})
}

func usageWeek(agents []agentsapp.Summary) []agentsapp.Summary {
	return usageInWindow(agents, func(a agentsapp.Summary) map[agentsapp.UsageRate]agentsapp.TokenUsage {
		return a.UsageWeek
	})
}

func usageInWindow(
	agents []agentsapp.Summary,
	window func(agentsapp.Summary) map[agentsapp.UsageRate]agentsapp.TokenUsage,
) []agentsapp.Summary {
	scoped := make([]agentsapp.Summary, 0, len(agents))
	for _, agent := range agents {
		usageMap := window(agent)
		var total agentsapp.TokenUsage
		for _, usage := range usageMap {
			total = total.Add(usage)
		}
		if total.Total() == 0 {
			continue
		}
		agent.Tokens = total
		agent.Usage = usageMap
		scoped = append(scoped, agent)
	}
	return scoped
}

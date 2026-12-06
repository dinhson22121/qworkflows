package application

import (
	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
)

func usageToday(agents []agentsapp.Summary) []agentsapp.Summary {
	today := make([]agentsapp.Summary, 0, len(agents))
	for _, agent := range agents {
		var total agentsdomain.TokenUsage
		for _, usage := range agent.TodayByFamily {
			total = total.Add(usage)
		}
		if total.Total() == 0 {
			continue
		}
		agent.Tokens = total
		agent.TokensByFamily = agent.TodayByFamily
		today = append(today, agent)
	}
	return today
}

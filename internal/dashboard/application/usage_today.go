package application

import (
	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

func usageToday(agents []agentsapp.Summary) []agentsapp.Summary {
	today := make([]agentsapp.Summary, 0, len(agents))
	for _, agent := range agents {
		var total agentsapp.TokenUsage
		for _, usage := range agent.UsageToday {
			total = total.Add(usage)
		}
		if total.Total() == 0 {
			continue
		}
		agent.Tokens = total
		agent.Usage = agent.UsageToday
		today = append(today, agent)
	}
	return today
}

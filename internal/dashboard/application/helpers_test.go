package application

import (
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
	dashboarddomain "github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

var testNow = time.Date(2026, time.December, 6, 12, 0, 0, 0, time.UTC)

var testPrices = dashboarddomain.PriceList{
	"claude-opus":   {Standard: dashboarddomain.Price{Input: 15}},
	"claude-sonnet": {Standard: dashboarddomain.Price{Input: 3}},
	"claude-haiku":  {Standard: dashboarddomain.Price{Input: 1}},
}

func runningAgent(id, team string) agentsapp.Summary {
	return agentsapp.Summary{
		ID:           id,
		Kind:         string(agentsdomain.KindSubagent),
		Project:      "thiepmoi",
		Team:         team,
		AgentType:    team + "-agent",
		Model:        "claude-sonnet-5",
		ModelFamily:  "sonnet",
		Status:       string(agentsdomain.StatusRunning),
		FirstSeen:    testNow.Add(-time.Minute),
		LastActivity: testNow,
		Duration:     time.Minute,
	}
}

func leadAgent(id string) agentsapp.Summary {
	agent := runningAgent(id, "lead")
	agent.Kind = string(agentsdomain.KindLead)
	agent.AgentType = ""
	return agent
}

func finishedAgent(agent agentsapp.Summary, activity time.Time) agentsapp.Summary {
	agent.Status = string(agentsdomain.StatusFinished)
	agent.LastActivity = activity
	return agent
}

func withUsage(agent agentsapp.Summary, family string, input int64) agentsapp.Summary {
	usage := agentsdomain.TokenUsage{Input: input}
	agent.Tokens = usage
	agent.Usage = usageOf(family, input)
	agent.UsageToday = usageOf(family, input)
	agent.ModelFamily = family
	return agent
}

func usageOf(family string, input int64) map[agentsdomain.UsageRate]agentsdomain.TokenUsage {
	return map[agentsdomain.UsageRate]agentsdomain.TokenUsage{rateOf(family): {Input: input}}
}

func rateOf(family string) agentsdomain.UsageRate {
	return agentsdomain.UsageRate{Model: "claude-" + family}
}

func builderWith(agents []agentsapp.Summary, inspector BranchInspector) BuildOverview {
	return BuildOverview{
		Agents:   fakeAgents{agents: agents},
		Branches: inspector,
		Prices:   testPrices,
	}
}

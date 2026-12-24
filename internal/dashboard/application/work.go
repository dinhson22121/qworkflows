package application

import agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"

func agentsByID(all []agentsapp.Summary) map[string]agentsapp.Summary {
	byID := make(map[string]agentsapp.Summary, len(all))
	for _, agent := range all {
		byID[agent.ID] = agent
	}
	return byID
}

func workOwner(agent agentsapp.Summary, agentByID map[string]agentsapp.Summary) agentsapp.Summary {
	if lead, ok := agentByID[agent.ParentID]; ok && agent.Branch == "" {
		return lead
	}
	return agent
}

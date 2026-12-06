package application

import (
	"slices"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
)

func selectAgent(running []agentsapp.Summary, selectedID string) agentsapp.Summary {
	if index := slices.IndexFunc(running, func(agent agentsapp.Summary) bool { return agent.ID == selectedID }); index >= 0 {
		return running[index]
	}
	if index := slices.IndexFunc(running, isLead); index >= 0 {
		return running[index]
	}
	if len(running) == 0 {
		return agentsapp.Summary{}
	}
	return running[0]
}

func workspaceAgents(running []agentsapp.Summary, selectedID string) []WorkspaceAgent {
	rows := make([]WorkspaceAgent, 0, len(running))
	for _, agent := range running {
		rows = append(rows, WorkspaceAgent{
			ID:       agent.ID,
			Team:     agent.Team,
			Type:     agentType(agent),
			Family:   agent.ModelFamily,
			Model:    agent.Model,
			Task:     agentTask(agent),
			Tokens:   agent.Tokens.Total(),
			Selected: agent.ID == selectedID,
		})
	}
	return rows
}

func isLead(agent agentsapp.Summary) bool {
	return agent.Kind == string(agentsdomain.KindLead)
}

func isSubagent(agent agentsapp.Summary) bool {
	return agent.Kind == string(agentsdomain.KindSubagent)
}

func isFinished(agent agentsapp.Summary) bool {
	return agent.Status == string(agentsdomain.StatusFinished)
}

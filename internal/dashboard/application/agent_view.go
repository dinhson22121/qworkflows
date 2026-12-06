package application

import (
	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
)

func isRunning(agent agentsapp.Summary) bool {
	return agent.Status == string(agentsdomain.StatusRunning)
}

func filterAgents(agents []agentsapp.Summary, keep func(agentsapp.Summary) bool) []agentsapp.Summary {
	filtered := make([]agentsapp.Summary, 0, len(agents))
	for _, agent := range agents {
		if keep(agent) {
			filtered = append(filtered, agent)
		}
	}
	return filtered
}

func agentType(agent agentsapp.Summary) string {
	if agent.Kind == string(agentsdomain.KindLead) {
		return leadType
	}
	return agent.AgentType
}

func agentTask(agent agentsapp.Summary) string {
	return firstNonEmpty(agent.Description, agent.Branch, agent.Project)
}

func agentCard(agent agentsapp.Summary) AgentCard {
	return AgentCard{
		ID:       agent.ID,
		Type:     agentType(agent),
		Family:   agent.ModelFamily,
		Task:     agentTask(agent),
		Project:  agent.Project,
		Source:   SourceClaudeCode,
		Duration: agent.Duration,
		Tokens:   agent.Tokens.Total(),
		Partial:  agent.Partial,
	}
}

func agentRow(agent agentsapp.Summary) AgentRow {
	return AgentRow{
		ID:       agent.ID,
		Type:     agentType(agent),
		Team:     agent.Team,
		Family:   agent.ModelFamily,
		Model:    agent.Model,
		Task:     agentTask(agent),
		Project:  agent.Project,
		Source:   SourceClaudeCode,
		Duration: agent.Duration,
		Tokens:   agent.Tokens.Total(),
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

package application

import (
	"slices"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

func isRunning(agent agentsapp.Summary) bool {
	return agent.Status == agentsapp.StatusRunning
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
	if agent.Kind == agentsapp.KindLead {
		return leadType
	}
	return agent.AgentType
}

func sourceOf(agent agentsapp.Summary) string {
	return firstNonEmpty(agent.Sandbox, agent.Tool, SourceClaudeCode)
}

func sourcesOf(agents []agentsapp.Summary) []string {
	var sources []string
	for _, agent := range agents {
		if source := sourceOf(agent); !slices.Contains(sources, source) {
			sources = append(sources, source)
		}
	}
	slices.Sort(sources)
	return sources
}

func agentTask(agent agentsapp.Summary) string {
	return firstNonEmpty(agent.Description, agent.Branch, agent.Project)
}

func agentCard(agent agentsapp.Summary) AgentCard {
	return AgentCard{
		ID:       agent.ID,
		Type:     agentType(agent),
		Family:   agent.ModelFamily,
		Model:    agent.Model,
		Task:     agentTask(agent),
		Project:  agent.Project,
		Source:   sourceOf(agent),
		Duration: agent.Duration,
		Tokens:   agent.Tokens.Total(),
		Partial:  agent.Partial,
		Started:  agent.FirstSeen,
		Activity: agent.Activity,
	}
}

func agentRow(agent agentsapp.Summary) AgentRow {
	return AgentRow{
		ID:       agent.ID,
		Type:     agentType(agent),
		Started:  agent.FirstSeen,
		Activity: agent.Activity,
		Family:   agent.ModelFamily,
		Model:    agent.Model,
		Task:     agentTask(agent),
		Project:  agent.Project,
		Source:   sourceOf(agent),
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

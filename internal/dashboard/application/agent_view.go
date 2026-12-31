package application

import (
	"slices"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

const recentMaxAge = 7 * 24 * time.Hour

func filterRecent(all []agentsapp.Summary, now time.Time) []agentsapp.Summary {
	cutoff := now.Add(-recentMaxAge)
	return filterAgents(all, func(agent agentsapp.Summary) bool {
		return isRunning(agent) || !agent.LastActivity.Before(cutoff)
	})
}

func isGraphLead(agent agentsapp.Summary) bool {
	return isLead(agent) && (isRunning(agent) || agent.Open)
}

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
	return firstNonEmpty(agent.Description, agent.Title, agent.Branch, agent.Project)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

package application

import (
	"slices"
	"strings"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

func buildConsole(running []agentsapp.Summary) []ConsoleLine {
	lines := make([]ConsoleLine, 0, len(running))
	for _, agent := range running {
		at := agent.Activity.Since
		if at.IsZero() {
			at = agent.LastActivity
		}
		lines = append(lines, ConsoleLine{
			At:     at,
			Type:   agentType(agent),
			Kind:   agent.Activity.Kind,
			Detail: strings.TrimSpace(agent.Activity.Detail),
		})
	}
	slices.SortStableFunc(lines, func(a, b ConsoleLine) int { return a.At.Compare(b.At) })
	return lastLines(lines, maxConsoleLines)
}

func lastLines(lines []ConsoleLine, limit int) []ConsoleLine {
	if len(lines) <= limit {
		return lines
	}
	return lines[len(lines)-limit:]
}

func latestLeadOrAgent(running []agentsapp.Summary) string {
	if lead, ok := latestAgent(running, isLead); ok {
		return lead.ID
	}
	if agent, ok := latestAgent(running, func(agentsapp.Summary) bool { return true }); ok {
		return agent.ID
	}
	return ""
}

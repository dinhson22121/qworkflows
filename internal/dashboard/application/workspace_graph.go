package application

import (
	"slices"
	"strings"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

func buildGraph(all, graphLeads []agentsapp.Summary, now time.Time) Graph {
	leads := filterAgents(graphLeads, isLead)
	slices.SortStableFunc(leads, compareLeads)
	shownLeads := leads[:min(len(leads), maxGraphLeads)]
	candidates := graphCandidates(all, leads, now)
	visible := visibleSubagents(candidates, shownLeads)
	var groups []GraphLead
	for _, lead := range shownLeads {
		group := graphLead(lead, visible)
		group.Hidden = childCount(candidates, lead.ID) - len(group.Subagents)
		groups = append(groups, group)
	}
	return Graph{
		Leads:           groups,
		HiddenLeads:     len(leads) - len(shownLeads),
		HiddenSubagents: len(candidates) - len(visible),
	}
}

func childCount(candidates []agentsapp.Summary, leadID string) int {
	return len(filterAgents(candidates, func(agent agentsapp.Summary) bool { return agent.ParentID == leadID }))
}

func graphCandidates(all, leads []agentsapp.Summary, now time.Time) []agentsapp.Summary {
	leadIDs := make(map[string]bool, len(leads))
	for _, lead := range leads {
		leadIDs[lead.ID] = true
	}
	cutoff := now.Add(-graphWindow)
	children := filterAgents(all, func(agent agentsapp.Summary) bool {
		return leadIDs[agent.ParentID] && isSubagent(agent) && isGraphVisible(agent, cutoff)
	})
	slices.SortStableFunc(children, compareByRelevance)
	return children
}

func visibleSubagents(candidates []agentsapp.Summary, shownLeads []agentsapp.Summary) []agentsapp.Summary {
	shown := make(map[string]bool, len(shownLeads))
	for _, lead := range shownLeads {
		shown[lead.ID] = true
	}
	visible := make([]agentsapp.Summary, 0, min(len(candidates), maxGraphNodes))
	for _, child := range candidates {
		if shown[child.ParentID] && len(visible) < maxGraphNodes {
			visible = append(visible, child)
		}
	}
	return visible
}

func graphLead(lead agentsapp.Summary, visible []agentsapp.Summary) GraphLead {
	group := GraphLead{
		ID:       lead.ID,
		Type:     agentType(lead),
		Tool:     lead.Tool,
		Project:  lead.Project,
		Family:   lead.ModelFamily,
		Model:    lead.Model,
		Task:     agentTask(lead),
		Activity: lead.Activity,
		Running:  isRunning(lead),
		Tokens:   lead.Tokens.Total(),

		FirstSeen: lead.FirstSeen,
	}
	for _, child := range visible {
		if child.ParentID != lead.ID {
			continue
		}
		group.Subagents = append(group.Subagents, graphNode(child))
		group.Delegating = group.Delegating || isRunning(child)
	}
	return group
}

func graphNode(agent agentsapp.Summary) GraphNode {
	return GraphNode{
		ID:       agent.ID,
		Activity: agent.Activity,
		Running:  isRunning(agent),
		Type:     agentType(agent),
		Family:   agent.ModelFamily,
		Model:    agent.Model,
		Task:     agentTask(agent),
		Tokens:   agent.Tokens.Total(),

		FirstSeen: agent.FirstSeen,
	}
}

func isGraphVisible(agent agentsapp.Summary, cutoff time.Time) bool {
	if isRunning(agent) {
		return true
	}
	return isFinished(agent) && !agent.LastActivity.Before(cutoff)
}

func compareLeads(a, b agentsapp.Summary) int {
	runningA, runningB := isRunning(a), isRunning(b)
	switch {
	case runningA && !runningB:
		return -1
	case runningB && !runningA:
		return 1
	}
	return compareByActivity(a, b)
}

func compareByActivity(a, b agentsapp.Summary) int {
	if order := b.LastActivity.Compare(a.LastActivity); order != 0 {
		return order
	}
	return compareByFirstSeen(a, b)
}

func compareByRelevance(a, b agentsapp.Summary) int {
	aRunning, bRunning := isRunning(a), isRunning(b)
	switch {
	case aRunning && bRunning:
		return compareByFirstSeen(a, b)
	case aRunning:
		return -1
	case bRunning:
		return 1
	}
	return compareByActivity(a, b)
}

func compareByFirstSeen(a, b agentsapp.Summary) int {
	if order := a.FirstSeen.Compare(b.FirstSeen); order != 0 {
		return order
	}
	return strings.Compare(a.ID, b.ID)
}

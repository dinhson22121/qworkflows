package application

import (
	"slices"
	"strings"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

func buildGraph(all, running []agentsapp.Summary, selected agentsapp.Summary, now time.Time) Graph {
	if selected.ID == "" {
		return Graph{}
	}
	lead, found := graphLead(all, running, selected)
	if !found {
		return Graph{}
	}
	return Graph{
		LeadID:     lead.ID,
		LeadFamily: lead.ModelFamily,
		Nodes:      graphNodes(all, lead.ID, now),
	}
}

func graphLead(all, running []agentsapp.Summary, selected agentsapp.Summary) (agentsapp.Summary, bool) {
	if isLead(selected) {
		return selected, true
	}
	if parent, ok := findLead(all, selected.ParentID); ok {
		return parent, true
	}
	return mostRecentRunningLead(running)
}

func findLead(all []agentsapp.Summary, id string) (agentsapp.Summary, bool) {
	index := slices.IndexFunc(all, func(agent agentsapp.Summary) bool {
		return agent.ID == id && isLead(agent)
	})
	if index < 0 {
		return agentsapp.Summary{}, false
	}
	return all[index], true
}

func mostRecentRunningLead(running []agentsapp.Summary) (agentsapp.Summary, bool) {
	leads := filterAgents(running, isLead)
	if len(leads) == 0 {
		return agentsapp.Summary{}, false
	}
	latest := slices.MaxFunc(leads, func(a, b agentsapp.Summary) int {
		return a.LastActivity.Compare(b.LastActivity)
	})
	return latest, true
}

func graphNodes(all []agentsapp.Summary, leadID string, now time.Time) []GraphNode {
	cutoff := now.Add(-graphWindow)
	children := filterAgents(all, func(agent agentsapp.Summary) bool {
		return agent.ParentID == leadID && isSubagent(agent) && isGraphVisible(agent, cutoff)
	})
	slices.SortStableFunc(children, compareByRelevance)
	children = children[:min(len(children), maxGraphNodes)]
	nodes := make([]GraphNode, 0, len(children))
	for _, child := range children {
		nodes = append(nodes, GraphNode{
			ID:       child.ID,
			Activity: child.Activity,
			Running:  isRunning(child),
			Type:     agentType(child),
			Family:   child.ModelFamily,
		})
	}
	return nodes
}

func isGraphVisible(agent agentsapp.Summary, cutoff time.Time) bool {
	if isRunning(agent) {
		return true
	}
	return isFinished(agent) && !agent.LastActivity.Before(cutoff)
}

func compareByRelevance(a, b agentsapp.Summary) int {
	if aRunning, bRunning := isRunning(a), isRunning(b); aRunning != bRunning {
		if aRunning {
			return -1
		}
		return 1
	}
	if order := b.LastActivity.Compare(a.LastActivity); order != 0 {
		return order
	}
	return compareByFirstSeen(a, b)
}

func compareByFirstSeen(a, b agentsapp.Summary) int {
	if order := a.FirstSeen.Compare(b.FirstSeen); order != 0 {
		return order
	}
	return strings.Compare(a.ID, b.ID)
}

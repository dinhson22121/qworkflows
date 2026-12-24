package application

import (
	"slices"
	"strings"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

func buildRooms(recent []agentsapp.Summary) []Room {
	groups := activeGroups(recent)
	slices.SortStableFunc(groups, compareGroupsByStart)
	rooms := make([]Room, 0, len(groups))
	for _, group := range groups {
		running := filterAgents(group.Agents, isRunning)
		slices.SortStableFunc(running, compareRoomAgents)
		cards := make([]AgentCard, 0, len(running))
		for _, agent := range running {
			cards = append(cards, agentCard(agent))
		}
		rooms = append(rooms, Room{
			Name:    firstNonEmpty(domain.TicketKey(group.Branch), group.Branch, group.Project),
			Branch:  group.Branch,
			Project: group.Project,
			Source:  firstNonEmpty(group.Sandbox, SourceClaudeCode),
			Agents:  cards,
		})
	}
	return rooms
}

func compareGroupsByStart(a, b workGroup) int {
	if order := firstRunningStart(a).Compare(firstRunningStart(b)); order != 0 {
		return order
	}
	return strings.Compare(a.Project+groupKeySeparator+a.Branch, b.Project+groupKeySeparator+b.Branch)
}

func firstRunningStart(group workGroup) time.Time {
	var first time.Time
	for _, agent := range filterAgents(group.Agents, isRunning) {
		if first.IsZero() || agent.FirstSeen.Before(first) {
			first = agent.FirstSeen
		}
	}
	return first
}

func compareRoomAgents(a, b agentsapp.Summary) int {
	if isLead(a) != isLead(b) {
		if isLead(a) {
			return -1
		}
		return 1
	}
	return compareByFirstSeen(a, b)
}

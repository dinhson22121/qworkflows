package application

import (
	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
	qgatedomain "github.com/dinhson22121/qworkflows/internal/qgateruns/domain"
)

func buildRooms(teams []string, running []agentsapp.Summary, inProgress []qgatedomain.WorkItem) []Room {
	rooms := make([]Room, 0, len(teams))
	for _, team := range teams {
		cards := roomCards(team, running)
		if team == agentsdomain.TeamQgate {
			cards = append(cards, qgateAgentCards(inProgress)...)
		}
		if team == agentsdomain.TeamOther && len(cards) == 0 {
			continue
		}
		rooms = append(rooms, Room{Team: team, Count: len(cards), Agents: cards})
	}
	return rooms
}

func roomCards(team string, running []agentsapp.Summary) []AgentCard {
	cards := make([]AgentCard, 0)
	for _, agent := range running {
		if agent.Team == team {
			cards = append(cards, agentCard(agent))
		}
	}
	return cards
}

package application

import (
	"context"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	qgatedomain "github.com/dinhson22121/qworkflows/internal/qgateruns/domain"
)

type BuildOverview struct {
	Agents          AgentLister
	Qgate           QgateReader
	Branches        BranchInspector
	PricePerMillion map[string]float64
	Teams           []string
}

func (b BuildOverview) Execute(ctx context.Context, rng Range, now time.Time) Overview {
	all := b.Agents.Execute(now)
	snapshot := b.Qgate.Execute()
	running := filterAgents(all, isRunning)
	inProgress := inProgressItems(snapshot.Items)
	prices := priceTable(b.PricePerMillion)
	models, totalTokens, totalCost := buildModels(agentsInRange(all, running, rng, now), prices)
	overview := Overview{
		Range:          rng,
		QgateConnected: snapshot.Connected,
		Rooms:          buildRooms(b.teams(), running, inProgress),
		Models:         models,
		TotalTokens:    totalTokens,
		TotalCost:      totalCost,
		Work:           append(claudeWorkCards(ctx, b.Branches, prices, all, snapshot.Items), qgateWorkCards(inProgress)...),
		Agents:         buildAgentRows(running, inProgress),
	}
	overview.KPIs = buildKPIs(overview, running, inProgress)
	return overview
}

func (b BuildOverview) teams() []string {
	if len(b.Teams) == 0 {
		return defaultTeams
	}
	return b.Teams
}

func buildAgentRows(running []agentsapp.Summary, inProgress []qgatedomain.WorkItem) []AgentRow {
	rows := make([]AgentRow, 0, len(running))
	for _, agent := range running {
		rows = append(rows, agentRow(agent))
	}
	return append(rows, qgateAgentRows(inProgress)...)
}

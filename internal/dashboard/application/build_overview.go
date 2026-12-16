package application

import (
	"context"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

type BuildOverview struct {
	Agents   AgentLister
	Branches BranchInspector
	Prices   domain.PriceList
	Teams    []string
}

func (b BuildOverview) Execute(ctx context.Context, rng Range, now time.Time) Overview {
	all := withCurrentBranches(ctx, b.Branches, b.Agents.Execute(now))
	running := filterAgents(all, isRunning)
	models, totalTokens, totalCost := buildModels(agentsInRange(all, running, rng, now), b.Prices)
	overview := Overview{
		Range:       rng,
		Rooms:       buildRooms(b.teams(), running),
		Models:      models,
		TotalTokens: totalTokens,
		TotalCost:   totalCost,
		Work:        claudeWorkCards(ctx, b.Branches, b.Prices, all),
		Agents:      buildAgentRows(running),
	}
	overview.KPIs = buildKPIs(overview, running)
	return overview
}

func (b BuildOverview) teams() []string {
	if len(b.Teams) == 0 {
		return defaultTeams
	}
	return b.Teams
}

func buildAgentRows(running []agentsapp.Summary) []AgentRow {
	rows := make([]AgentRow, 0, len(running))
	for _, agent := range running {
		rows = append(rows, agentRow(agent))
	}
	return rows
}

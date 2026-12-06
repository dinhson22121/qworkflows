package application

import (
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

type BuildWorkspace struct {
	Agents          AgentLister
	Qgate           QgateReader
	Limits          LimitsReader
	PricePerMillion map[string]float64
}

func (b BuildWorkspace) Execute(selectedID string, now time.Time) Workspace {
	all := b.Agents.Execute(now)
	snapshot := b.Qgate.Execute()
	running := filterAgents(all, isRunning)
	inProgress := inProgressItems(snapshot.Items)
	today := activeSince(all, domain.StartOfDay(now))
	models, totalTokens, totalCost := buildModels(today, priceTable(b.PricePerMillion))
	selected := selectAgent(running, selectedID)
	return Workspace{
		QgateConnected: snapshot.Connected,
		KPIs:           buildWorkspaceKPIs(running, inProgress, today, models),
		Limits:         b.limits(),
		Agents:         workspaceAgents(running, selected.ID),
		Graph:          buildGraph(all, running, selected, now),
		Feed:           buildFeed(all, now),
		Models:         models,
		TotalTokens:    totalTokens,
		TotalCost:      totalCost,
		SelectedID:     selected.ID,
	}
}

func (b BuildWorkspace) limits() *Limits {
	if b.Limits == nil {
		return nil
	}
	limits, ok := b.Limits.Read()
	if !ok {
		return nil
	}
	return &limits
}

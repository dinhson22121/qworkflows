package application

import (
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

type BuildWorkspace struct {
	Agents AgentLister
	Limits LimitsReader
	Prices domain.PriceList
}

func (b BuildWorkspace) Execute(selectedID string, now time.Time) Workspace {
	all := b.Agents.Execute(now)
	running := filterAgents(all, isRunning)
	today := usageToday(all)
	models, totalTokens, totalCost := buildModels(today, b.Prices)
	selected := selectAgent(running, selectedID)
	return Workspace{
		KPIs:        buildWorkspaceKPIs(running, today, models),
		Limits:      b.limits(),
		Agents:      workspaceAgents(running, selected.ID),
		Graph:       buildGraph(all, running, selected, now),
		Feed:        buildFeed(all, now),
		Models:      models,
		TotalTokens: totalTokens,
		TotalCost:   totalCost,
		SelectedID:  selected.ID,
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

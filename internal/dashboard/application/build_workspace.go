package application

import (
	"math"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

type BuildWorkspace struct {
	Agents          AgentLister
	Limits          LimitsReader
	PricePerMillion map[string]float64
}

func (b BuildWorkspace) Execute(selectedID string, now time.Time) Workspace {
	all := b.Agents.Execute(now)
	running := filterAgents(all, isRunning)
	today := usageToday(all)
	models, totalTokens, totalCost := buildModels(today, priceTable(b.PricePerMillion))
	selected := selectAgent(running, selectedID)
	return Workspace{
		KPIs:        buildWorkspaceKPIs(running, today, models),
		Limits:      b.limits(now),
		Agents:      workspaceAgents(running, selected.ID),
		Graph:       buildGraph(all, running, selected, now),
		Feed:        buildFeed(all, now),
		Models:      models,
		TotalTokens: totalTokens,
		TotalCost:   totalCost,
		SelectedID:  selected.ID,
	}
}

func (b BuildWorkspace) limits(now time.Time) Limits {
	if b.Limits == nil {
		return Limits{}
	}
	saved, err := b.Limits.Load()
	if err != nil {
		return Limits{}
	}
	current := saved.Current(now)
	return Limits{FiveHour: limitUsage(current.FiveHour, now), SevenDay: limitUsage(current.SevenDay, now)}
}

func limitUsage(window *domain.LimitWindow, now time.Time) *LimitUsage {
	if window == nil {
		return nil
	}
	return &LimitUsage{
		Percent:  int(math.Round(window.UsedPercent)),
		ResetsAt: window.ResetsAt,
		ResetsIn: window.ResetsAt.Sub(now),
	}
}

package application

import (
	"math"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

type BuildWorkspace struct {
	Agents AgentLister
	Limits LimitsReader
	Prices domain.PriceList
}

func (b BuildWorkspace) Execute(selectedID string, now time.Time) Workspace {
	recent := filterRecent(b.Agents.Execute(now), now)
	running := filterAgents(recent, isRunning)
	graphLeads := filterAgents(recent, isGraphLead)
	today := usageToday(recent)
	models, totalTokens, totalCost := buildModels(today, b.Prices)
	selected := selectAgent(running, graphLeads, selectedID)
	return Workspace{
		KPIs:        buildWorkspaceKPIs(running, today, models),
		Limits:      b.limits(now),
		Agents:      workspaceAgents(running, selected.ID),
		Graph:       buildGraph(recent, graphLeads, now),
		Feed:        buildFeed(recent, now),
		Console:     buildConsole(running),
		Models:      models,
		TotalTokens: totalTokens,
		TotalCost:   totalCost,
		SelectedID:  selected.ID,
		TerminalID:  latestLeadOrAgent(running),
		Recent:      recent,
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

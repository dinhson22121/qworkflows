package application

import (
	"strings"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

type BuildOverview struct {
	Agents      AgentLister
	Prices      domain.PriceList
	Sources     SourceInspector
	Limits      LimitsReader
	Budgets     BudgetReader
	HistoryDays int
}

type listed []agentsapp.Summary

func (l listed) Execute(time.Time) []agentsapp.Summary { return l }

func (b BuildOverview) Execute(query OverviewQuery, now time.Time) Overview {
	all := b.Agents.Execute(now)
	running := filterAgents(all, isRunning)
	overview := b.report(all, query.Days, now)
	overview.BurnPerMinute = burnPerMinute(all)
	overview.Limits = BuildWorkspace{Limits: b.Limits}.limits(now)
	overview.Budget = budgetStatus(loadBudget(b.Budgets), overview.Today, now)
	overview.Sources = buildSourceStatuses(b.Sources, all)
	overview.Companion = buildCompanion(running, all, now)
	b.fillAgents(&overview, all, now)
	return overview
}

func (b BuildOverview) report(all []agentsapp.Summary, requested int, now time.Time) Overview {
	usage := BuildUsage{Agents: listed(all), Prices: b.Prices, HistoryDays: b.HistoryDays}
	report := usage.Execute(UsageQuery{Days: requested}, now)
	overview := Overview{Ranges: append([]int{todayRange}, report.AvailableRanges...)}
	today := report.Daily[len(report.Daily)-1]
	overview.Today = today.UsageTally
	if requested != report.Days {
		overview.Days, overview.Total, overview.Models = todayRange, today.UsageTally, report.Chosen.Models
		overview.Trend = usage.hourlyTrend(all, now)
		overview.Top = usage.topSpenders(all, []time.Time{today.Date})
		return overview
	}
	overview.Days, overview.Total, overview.Models = report.Days, report.Total, report.Models
	var dates []time.Time
	for _, day := range report.Daily {
		dates = append(dates, day.Date)
		overview.Trend = append(overview.Trend, TrendPoint{At: day.Date, Tokens: day.Tokens, Cost: day.Cost})
	}
	overview.Top = usage.topSpenders(all, dates)
	return overview
}

func buildSourceStatuses(inspector SourceInspector, all []agentsapp.Summary) []DataSource {
	if inspector == nil {
		return []DataSource{}
	}
	sources := inspector.Sources()
	if len(sources) == 0 {
		return []DataSource{}
	}
	latest := latestActivityBySource(all)
	out := make([]DataSource, len(sources))
	for i, src := range sources {
		src.LastActivity = latest[sourceKey(src.Kind, src.Name)]
		out[i] = src
	}
	return out
}

func latestActivityBySource(all []agentsapp.Summary) map[string]time.Time {
	latest := make(map[string]time.Time)
	for _, agent := range all {
		key := agentSourceKey(agent)
		if agent.LastActivity.After(latest[key]) {
			latest[key] = agent.LastActivity
		}
	}
	return latest
}

func agentSourceKey(agent agentsapp.Summary) string {
	if agent.Tool == agentsapp.ToolAgy {
		return sourceKey(SourceKindAgy, "")
	}
	if strings.TrimSpace(agent.Sandbox) != "" {
		return sourceKey(SourceKindSandbox, agent.Sandbox)
	}
	return sourceKey(SourceKindClaude, "")
}

func sourceKey(kind, name string) string {
	if kind == SourceKindSandbox {
		return kind + ":" + name
	}
	return kind
}

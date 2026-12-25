package app

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
	companionapp "github.com/dinhson22121/qworkflows/internal/companion/application"
	dashboardapp "github.com/dinhson22121/qworkflows/internal/dashboard/application"
	dashboardinfra "github.com/dinhson22121/qworkflows/internal/dashboard/infrastructure"
	leadchatapi "github.com/dinhson22121/qworkflows/internal/leadchat/api"
	leadchatdomain "github.com/dinhson22121/qworkflows/internal/leadchat/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/config"
)

const (
	maxViewLine    = 220
	maxViewRows    = 12
	viewRecentSpan = 30 * time.Minute
	viewTimeLayout = "2006-01-02 15:04"
)

type observatoryAdapter struct {
	agents    agentsapp.ListAgents
	workspace dashboardapp.BuildWorkspace
	history   dashboardapp.BuildHistory
	leads     leadchatapi.ListUseCase
	now       func() time.Time
	line      func(string) string
}

func newObservatoryAdapter(cfg config.Config, agents agentsapp.ListAgents, leads leadchatapi.ListUseCase) observatoryAdapter {
	return observatoryAdapter{
		agents:    agents,
		workspace: dashboardapp.BuildWorkspace{Agents: agents, Limits: dashboardinfra.LimitsFile{Path: cfg.LimitsFile}, Prices: pricesFrom(cfg)},
		history:   dashboardapp.BuildHistory{Agents: agents, Prices: pricesFrom(cfg)},
		leads:     leads,
		now:       time.Now,
		line:      shortLine,
	}
}

func shortLine(text string) string {
	clean := []rune(strings.Join(strings.Fields(agentsdomain.Redact(text)), " "))
	return string(clean[:min(len(clean), maxViewLine)])
}

func (o observatoryAdapter) Agents(ctx context.Context) (string, error) {
	now := o.now()
	ws := o.workspace.Execute("", now)
	rows := []string{fmt.Sprintf("running=%d leads=%d subagents=%d tokens_today=%d cost_today_usd=%.4f", ws.KPIs.RunningAgents, ws.KPIs.Leads, ws.KPIs.Subagents, ws.KPIs.TokensToday, ws.TotalCost)}
	shown := 0
	for _, a := range o.agents.Execute(now) {
		if a.Status != string(agentsdomain.StatusRunning) || shown == maxViewRows {
			continue
		}
		shown++
		rows = append(rows, o.line(fmt.Sprintf("- agent %s %s in %s: %s %s; task: %s; tokens=%d; minutes=%d", a.AgentType, a.ModelFamily, a.Project, a.Activity.Kind, a.Activity.Detail, taskOf(a), a.Tokens.Total(), int(a.Duration.Minutes()))))
	}
	for _, lead := range o.leads.Execute(companionapp.UserFrom(ctx)) {
		rows = append(rows, o.line(fmt.Sprintf("- lead id=%s project=%s state=%s title=%s", lead.ID, lead.Project, lead.State, lead.Title)))
	}
	return strings.Join(rows, "\n"), nil
}

func (o observatoryAdapter) History(_ context.Context, query string) (string, error) {
	page := o.history.Execute(dashboardapp.HistoryFilter{Query: query, Limit: maxViewRows}, o.now())
	rows := []string{fmt.Sprintf("sessions=%d matching_groups=%d", page.TotalSessions, page.TotalGroups)}
	for _, g := range page.Groups[:min(len(page.Groups), maxViewRows)] {
		rows = append(rows, o.line(fmt.Sprintf("- %s %s in %s: %s; tokens=%d cost_usd=%.4f; last %s", g.Task, g.Description, g.Project, g.Status, g.Tokens.Total, g.Cost, g.LastActivity.Format(viewTimeLayout))))
	}
	return strings.Join(rows, "\n"), nil
}

func (o observatoryAdapter) Cost(context.Context) (string, error) {
	ws := o.workspace.Execute("", o.now())
	rows := []string{fmt.Sprintf("today tokens=%d cost_usd=%.4f", ws.TotalTokens, ws.TotalCost)}
	for _, m := range ws.Models {
		rows = append(rows, o.line(fmt.Sprintf("- %s: tokens=%d cost_usd=%.4f agents=%d", m.Family, m.Tokens, m.Cost, m.Agents)))
	}
	return strings.Join(rows, "\n"), nil
}

func taskOf(a agentsapp.Summary) string {
	return cmp.Or(a.Description, a.Branch, a.Project)
}

type signalAdapter struct {
	view observatoryAdapter
}

func (s signalAdapter) Signals(_ context.Context, user string) []companionapp.Signal {
	now := s.view.now()
	var out []companionapp.Signal
	for _, a := range s.view.agents.Execute(now) {
		if now.Sub(a.LastActivity) <= viewRecentSpan {
			out = append(out, s.agentSignals(a)...)
		}
	}
	for _, lead := range s.view.leads.Execute(user) {
		if lead.State == leadchatdomain.StateWaitingApproval {
			out = append(out, companionapp.Signal{Kind: companionapp.EventWaiting, Key: "lead:" + lead.ID, Subject: s.view.line(lead.Title), Detail: s.view.line("lead waits for approval in " + lead.Project)})
		}
	}
	return out
}

func (s signalAdapter) agentSignals(a agentsapp.Summary) []companionapp.Signal {
	signal := func(kind companionapp.EventKind, prefix, what string) companionapp.Signal {
		return companionapp.Signal{Kind: kind, Key: prefix + a.ID, Subject: s.view.line(taskOf(a)), Detail: s.view.line(what + ": " + a.AgentType + " in " + a.Project), At: a.LastFailureAt}
	}
	running := a.Status == string(agentsdomain.StatusRunning)
	var out []companionapp.Signal
	switch {
	case running && a.Activity.Kind == agentsapp.ActivityWaiting:
		out = append(out, signal(companionapp.EventWaiting, "waiting:", "agent waits"))
	case !running || a.Activity.Kind == agentsapp.ActivityReplied:
		out = append(out, signal(companionapp.EventFinished, "finished:", "work finished"))
	}
	if !a.LastFailureAt.IsZero() {
		out = append(out, signal(companionapp.EventRepeatedFailure, "failing:", "tools keep failing"))
	}
	return out
}

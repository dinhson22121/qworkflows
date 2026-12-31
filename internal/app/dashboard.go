package app

import (
	"net/http"
	"time"

	dashboardapi "github.com/dinhson22121/qworkflows/internal/dashboard/api"
	dashboardapp "github.com/dinhson22121/qworkflows/internal/dashboard/application"
	dashboarddomain "github.com/dinhson22121/qworkflows/internal/dashboard/domain"
	dashboardinfra "github.com/dinhson22121/qworkflows/internal/dashboard/infrastructure"
	leadchatapi "github.com/dinhson22121/qworkflows/internal/leadchat/api"
	leadchatdomain "github.com/dinhson22121/qworkflows/internal/leadchat/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/config"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

func newDashboardDeps(cfg config.Config, agents agentLister, renderer *web.Renderer, bundle *i18n.Bundle, leads leadchatapi.ListUseCase) dashboardapi.Deps {
	budgets := dashboardinfra.BudgetFile{Path: cfg.BudgetFile}
	overview := dashboardapp.BuildOverview{
		Agents:      agents,
		Prices:      pricesFrom(cfg),
		Limits:      dashboardinfra.LimitsFile{Path: cfg.LimitsFile},
		Budgets:     budgets,
		HistoryDays: historyDays(cfg),
		Sources: dashboardinfra.SourceInspector{
			TranscriptsDir: cfg.TranscriptsDir,
			AgyDir:         cfg.AgyDir,
			SandboxesDir:   cfg.SandboxesDir,
		},
	}
	return dashboardapi.Deps{
		Overview: overview,
		Budget:   dashboardapp.SetBudget{Store: budgets},
		Check:    dashboardapp.CheckBudget{Agents: agents, Prices: pricesFrom(cfg), Budgets: budgets},
		Leads:    waitingLeadAdapter{list: leads},
		Renderer: renderer,
		Bundle:   bundle,
		Now:      time.Now,
	}
}

func historyDays(cfg config.Config) int {
	if cfg.HistoryDays <= 0 {
		return config.DefaultHistoryDays
	}
	return cfg.HistoryDays
}

type waitingLeadAdapter struct {
	list leadchatapi.ListUseCase
}

func (a waitingLeadAdapter) WaitingLeads(r *http.Request) []dashboardapi.WaitingLead {
	user := sessionEmail(r)
	if user == "" {
		return nil
	}
	sessions := a.list.Execute(user)
	out := make([]dashboardapi.WaitingLead, 0, len(sessions))
	for _, sess := range sessions {
		if sess.State == leadchatdomain.StateWaitingApproval {
			out = append(out, dashboardapi.WaitingLead{
				LeadID:       sess.ID,
				CLISessionID: sess.CLISessionID,
			})
		}
	}
	return out
}

func pricesFrom(cfg config.Config) dashboarddomain.PriceList {
	overrides := make(map[string]dashboarddomain.Price, len(cfg.PriceOverrides))
	for model, price := range cfg.PriceOverrides {
		overrides[model] = dashboarddomain.Price(price)
	}
	return dashboarddomain.APIListPrices().With(overrides)
}

type leadIndexAdapter struct {
	index leadchatapi.LeadIndex
}

func (a leadIndexAdapter) Index(r *http.Request) dashboardapi.ChatPanelResult {
	byCLI, waiting := a.index.Index(r)
	return dashboardapi.ChatPanelResult{LeadByCLISession: byCLI, WaitingCLI: waiting}
}

type panelAdapter struct {
	panel leadchatapi.Panel
}

func (a panelAdapter) Panel(r *http.Request, page web.Page, q dashboardapi.PanelRequest) dashboardapi.PanelResult {
	content := a.panel.Content(r, page, leadchatapi.PanelQuery(q))
	return dashboardapi.PanelResult(content)
}

func newWorkspaceDeps(cfg config.Config, agents agentLister, renderer *web.Renderer, bundle *i18n.Bundle, chat dashboardapi.ChatPanel) dashboardapi.WorkspaceDeps {
	workspace := dashboardapp.BuildWorkspace{
		Agents: agents,
		Limits: dashboardinfra.LimitsFile{Path: cfg.LimitsFile},
		Prices: pricesFrom(cfg),
	}
	return dashboardapi.WorkspaceDeps{Workspace: workspace, Chat: chat, Renderer: renderer, Bundle: bundle, Now: time.Now}
}

func newHistoryDeps(cfg config.Config, agents agentLister, renderer *web.Renderer, bundle *i18n.Bundle) dashboardapi.HistoryDeps {
	history := dashboardapp.BuildHistory{
		Agents: agents,
		Prices: pricesFrom(cfg),
	}
	return dashboardapi.HistoryDeps{History: history, Renderer: renderer, Bundle: bundle, HomeDir: cfg.HomeDir, Now: time.Now}
}

func newUsageDeps(cfg config.Config, agents agentLister, renderer *web.Renderer, bundle *i18n.Bundle) dashboardapi.UsageDeps {
	usage := dashboardapp.BuildUsage{
		Agents:      agents,
		Prices:      pricesFrom(cfg),
		HistoryDays: historyDays(cfg),
	}
	return dashboardapi.UsageDeps{Usage: usage, Renderer: renderer, Bundle: bundle, Now: time.Now}
}

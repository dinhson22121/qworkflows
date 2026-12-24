package app

import (
	"net/http"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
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

func newDashboardDeps(cfg config.Config, agents agentsapp.ListAgents, renderer *web.Renderer, bundle *i18n.Bundle, leads leadchatapi.ListUseCase) dashboardapi.Deps {
	overview := dashboardapp.BuildOverview{
		Agents: agents,
		Prices: pricesFrom(cfg),
		Sources: dashboardinfra.SourceInspector{
			TranscriptsDir: cfg.TranscriptsDir,
			AgyDir:         cfg.AgyDir,
			SandboxesDir:   cfg.SandboxesDir,
		},
	}
	return dashboardapi.Deps{
		Overview: overview,
		Leads:    waitingLeadAdapter{list: leads},
		Renderer: renderer,
		Bundle:   bundle,
		Now:      time.Now,
	}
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

type chatPanelAdapter struct {
	panel leadchatapi.Panel
}

func (a chatPanelAdapter) RenderPanel(r *http.Request, page web.Page, leadID string, forceAgent bool) (dashboardapi.ChatPanelResult, error) {
	res, err := a.panel.RenderPanel(r, page, leadID, forceAgent)
	if err != nil {
		return dashboardapi.ChatPanelResult{}, err
	}
	return dashboardapi.ChatPanelResult{
		HTML:             res.HTML,
		HeadHTML:         res.HeadHTML,
		NewButtonHTML:    res.NewButtonHTML,
		StartFormHTML:    res.StartFormHTML,
		Labels:           res.Labels,
		HasLeads:         res.HasLeads,
		HasSelectedLead:  res.HasSelectedLead,
		SelectedLeadID:   res.SelectedLeadID,
		LeadByCLISession: res.LeadByCLISession,
		WaitingCLI:       res.WaitingCLI,
	}, nil
}

func newWorkspaceDeps(cfg config.Config, agents agentsapp.ListAgents, renderer *web.Renderer, bundle *i18n.Bundle, chat dashboardapi.ChatPanel) dashboardapi.WorkspaceDeps {
	workspace := dashboardapp.BuildWorkspace{
		Agents: agents,
		Limits: dashboardinfra.LimitsFile{Path: cfg.LimitsFile},
		Prices: pricesFrom(cfg),
	}
	return dashboardapi.WorkspaceDeps{Workspace: workspace, Chat: chat, Renderer: renderer, Bundle: bundle, Now: time.Now}
}

func newHistoryDeps(cfg config.Config, agents agentsapp.ListAgents, renderer *web.Renderer, bundle *i18n.Bundle) dashboardapi.HistoryDeps {
	history := dashboardapp.BuildHistory{
		Agents: agents,
		Prices: pricesFrom(cfg),
	}
	return dashboardapi.HistoryDeps{History: history, Renderer: renderer, Bundle: bundle, Now: time.Now}
}

func newUsageDeps(cfg config.Config, agents agentsapp.ListAgents, renderer *web.Renderer, bundle *i18n.Bundle) dashboardapi.UsageDeps {
	days := cfg.HistoryDays
	if days <= 0 {
		days = config.DefaultHistoryDays
	}
	usage := dashboardapp.BuildUsage{
		Agents:      agents,
		Prices:      pricesFrom(cfg),
		HistoryDays: days,
	}
	return dashboardapi.UsageDeps{Usage: usage, Renderer: renderer, Bundle: bundle, Now: time.Now}
}

package app

import (
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	dashboardapi "github.com/dinhson22121/qworkflows/internal/dashboard/api"
	dashboardapp "github.com/dinhson22121/qworkflows/internal/dashboard/application"
	dashboarddomain "github.com/dinhson22121/qworkflows/internal/dashboard/domain"
	dashboardinfra "github.com/dinhson22121/qworkflows/internal/dashboard/infrastructure"
	leadchatapi "github.com/dinhson22121/qworkflows/internal/leadchat/api"
	"github.com/dinhson22121/qworkflows/internal/platform/config"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

func newDashboardDeps(cfg config.Config, agents agentsapp.ListAgents, renderer *web.Renderer, bundle *i18n.Bundle, chat dashboardapi.ChatPanel) dashboardapi.Deps {
	overview := dashboardapp.BuildOverview{
		Agents:  agents,
		Prices:  pricesFrom(cfg),
		Sources: sourceInspector{cfg: cfg},
	}
	return dashboardapi.Deps{Overview: overview, Chat: chat, Renderer: renderer, Bundle: bundle, Now: time.Now}
}

type sourceInspector struct {
	cfg config.Config
}

func (s sourceInspector) Sources() []dashboardapp.DataSource {
	home, _ := os.UserHomeDir()
	sources := []dashboardapp.DataSource{
		{
			Name:      "Claude Code",
			Kind:      dashboardapp.SourceKindClaude,
			Path:      shortenHomePath(s.cfg.TranscriptsDir, home),
			Available: dirExists(s.cfg.TranscriptsDir),
		},
		{
			Name:      "agy",
			Kind:      dashboardapp.SourceKindAgy,
			Path:      shortenHomePath(s.cfg.AgyDir, home),
			Available: dirExists(s.cfg.AgyDir),
		},
	}
	for _, name := range listSandboxDirs(s.cfg.SandboxesDir) {
		dir := filepath.Join(s.cfg.SandboxesDir, name)
		sources = append(sources, dashboardapp.DataSource{
			Name:      name,
			Kind:      dashboardapp.SourceKindSandbox,
			Path:      shortenHomePath(dir, home),
			Available: true,
		})
	}
	return sources
}

func dirExists(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func listSandboxDirs(root string) []string {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	return names
}

func shortenHomePath(path, home string) string {
	clean := filepath.Clean(path)
	if home == "" {
		return clean
	}
	cleanHome := filepath.Clean(home)
	if clean == cleanHome {
		return "~"
	}
	if strings.HasPrefix(clean, cleanHome+string(filepath.Separator)) {
		return "~" + strings.TrimPrefix(clean, cleanHome)
	}
	return clean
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

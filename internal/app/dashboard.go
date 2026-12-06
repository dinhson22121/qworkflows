package app

import (
	"context"
	"os/exec"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	dashboardapi "github.com/dinhson22121/qworkflows/internal/dashboard/api"
	dashboardapp "github.com/dinhson22121/qworkflows/internal/dashboard/application"
	dashboardinfra "github.com/dinhson22121/qworkflows/internal/dashboard/infrastructure"
	"github.com/dinhson22121/qworkflows/internal/platform/config"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
	qgateapp "github.com/dinhson22121/qworkflows/internal/qgateruns/application"
	qgateinfra "github.com/dinhson22121/qworkflows/internal/qgateruns/infrastructure"
)

const (
	qgatePollInterval = 5 * time.Second
	ghBinary          = "gh"
)

type qgateModule struct {
	store  *qgateapp.Store
	poller qgateinfra.Poller
}

func newQgateModule(cfg config.Config) qgateModule {
	store := &qgateapp.Store{}
	source := qgateinfra.NewHTTPRunSource(cfg.QgateURL, qgateinfra.Auth{Token: cfg.QgateToken, Cookie: cfg.QgateCookie}, nil)
	refresh := &qgateapp.RefreshRuns{RunSource: source, Store: store}
	return qgateModule{store: store, poller: qgateinfra.Poller{Refresher: refresh, Interval: qgatePollInterval}}
}

func (m qgateModule) run(ctx context.Context) {
	m.poller.Run(ctx)
}

func newDashboardDeps(cfg config.Config, agents agentsapp.ListAgents, qgate qgateModule, renderer *web.Renderer, bundle *i18n.Bundle) dashboardapi.Deps {
	inspector := dashboardinfra.NewGitInspector(dashboardinfra.ExecRunner{}, ghAvailable, 0, nil)
	overview := dashboardapp.BuildOverview{
		Agents:          agents,
		Qgate:           qgateapp.ListWorkItems{Store: qgate.store},
		Branches:        inspector,
		PricePerMillion: cfg.PricePerMillion,
	}
	return dashboardapi.Deps{Overview: overview, Renderer: renderer, Bundle: bundle, Now: time.Now}
}

func ghAvailable() bool {
	_, err := exec.LookPath(ghBinary)
	return err == nil
}

func newWorkspaceDeps(cfg config.Config, agents agentsapp.ListAgents, qgate qgateModule, renderer *web.Renderer, bundle *i18n.Bundle) dashboardapi.WorkspaceDeps {
	workspace := dashboardapp.BuildWorkspace{
		Agents:          agents,
		Qgate:           qgateapp.ListWorkItems{Store: qgate.store},
		PricePerMillion: cfg.PricePerMillion,
	}
	return dashboardapi.WorkspaceDeps{Workspace: workspace, Renderer: renderer, Bundle: bundle, Now: time.Now}
}

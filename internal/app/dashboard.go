package app

import (
	"os/exec"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	dashboardapi "github.com/dinhson22121/qworkflows/internal/dashboard/api"
	dashboardapp "github.com/dinhson22121/qworkflows/internal/dashboard/application"
	dashboardinfra "github.com/dinhson22121/qworkflows/internal/dashboard/infrastructure"
	"github.com/dinhson22121/qworkflows/internal/platform/config"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const ghBinary = "gh"

func newDashboardDeps(cfg config.Config, agents agentsapp.ListAgents, renderer *web.Renderer, bundle *i18n.Bundle) dashboardapi.Deps {
	inspector := dashboardinfra.NewGitInspector(dashboardinfra.ExecRunner{}, ghAvailable, 0, nil)
	overview := dashboardapp.BuildOverview{
		Agents:          agents,
		Branches:        inspector,
		PricePerMillion: cfg.PricePerMillion,
	}
	return dashboardapi.Deps{Overview: overview, Renderer: renderer, Bundle: bundle, Now: time.Now}
}

func ghAvailable() bool {
	_, err := exec.LookPath(ghBinary)
	return err == nil
}

func newWorkspaceDeps(cfg config.Config, agents agentsapp.ListAgents, renderer *web.Renderer, bundle *i18n.Bundle) dashboardapi.WorkspaceDeps {
	workspace := dashboardapp.BuildWorkspace{
		Agents:          agents,
		Limits:          dashboardinfra.LimitsFile{Path: cfg.LimitsFile},
		PricePerMillion: cfg.PricePerMillion,
	}
	return dashboardapi.WorkspaceDeps{Workspace: workspace, Renderer: renderer, Bundle: bundle, Now: time.Now}
}

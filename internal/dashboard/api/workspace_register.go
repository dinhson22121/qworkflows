package api

import (
	"net/http"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	routeWorkspace     = "GET /workspace"
	workspacePath      = "/workspace"
	workspaceTemplate  = "workspace.html"
	workspaceBodyClass = "workspace-body"
	queryAgent         = "agent"
)

var workspaceScripts = []string{"typing.js", "terminal.js", "live.js", "workspace.js"}

type WorkspaceUseCase interface {
	Execute(selectedID string, now time.Time) application.Workspace
}

type WorkspaceDeps struct {
	Workspace WorkspaceUseCase
	Renderer  *web.Renderer
	Bundle    *i18n.Bundle
	Now       func() time.Time
}

type workspaceHandler struct {
	deps WorkspaceDeps
}

func RegisterWorkspace(mux *http.ServeMux, deps WorkspaceDeps) {
	h := workspaceHandler{deps: withWorkspaceDefaults(deps)}
	mux.HandleFunc(routeWorkspace, h.workspace)
}

func withWorkspaceDefaults(deps WorkspaceDeps) WorkspaceDeps {
	if deps.Now == nil {
		deps.Now = time.Now
	}
	return deps
}

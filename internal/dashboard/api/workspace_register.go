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
	queryLead          = "lead"
	queryNew           = "new"
	queryPanel         = "panel"
	panelChat          = "chat"
	navWorkspace       = "workspace"
)

var workspaceScripts = []string{"session.js", "typing.js", "terminal.js", "patch.js", "live.js", "chat.js", "enlarge.js", "workspace.js", "radar_layout_model.js", "radar_layout_paint.js", "radar_layout.js", "radar_3d_model.js", "radar_3d_paint.js", "workspace_radar.js", "radar_3d.js", "pane.js"}

type ChatPanelResult struct {
	LeadByCLISession map[string]string
	WaitingCLI       map[string]bool
}

type ChatPanel interface {
	Index(r *http.Request) ChatPanelResult
}

type WorkspaceUseCase interface {
	Execute(selectedID string, now time.Time) application.Workspace
}

type WorkspaceDeps struct {
	Workspace WorkspaceUseCase
	Chat      ChatPanel
	Panel     PanelSource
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

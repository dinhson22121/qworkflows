package api

import (
	"html/template"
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
	queryPanel         = "panel"
	panelChat          = "chat"
)

var workspaceScripts = []string{"typing.js", "terminal.js", "chat.js", "live.js", "companion3d.js", "companion.js", "workspace.js"}

type ChatPanelResult struct {
	HTML             template.HTML
	HeadHTML         template.HTML
	NewButtonHTML    template.HTML
	StartFormHTML    template.HTML
	Labels           string
	HasLeads         bool
	HasSelectedLead  bool
	SelectedLeadID   string
	LeadByCLISession map[string]string
	WaitingCLI       map[string]bool
}

type ChatPanel interface {
	RenderPanel(r *http.Request, page web.Page, leadID string, forceAgent bool) (ChatPanelResult, error)
}

type WorkspaceUseCase interface {
	Execute(selectedID string, now time.Time) application.Workspace
}

type WorkspaceDeps struct {
	Workspace WorkspaceUseCase
	Chat      ChatPanel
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

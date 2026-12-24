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
	chatPath           = "/chat"
	workspaceTemplate  = "workspace.html"
	workspaceBodyClass = "workspace-body"
	queryAgent         = "agent"
	queryLead          = "lead"
	queryNew           = "new"
	queryPanel         = "panel"
	panelChat          = "chat"
	navWorkspace       = "workspace"
)

var workspaceScripts = []string{"typing.js", "terminal.js", "live.js", "companion3d.js", "companion.js", "workspace.js"}

// ChatPanelResult carries the lead links the Workspace needs; the Chat page renders the conversations.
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

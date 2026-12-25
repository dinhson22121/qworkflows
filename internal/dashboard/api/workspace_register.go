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

var workspaceScripts = []string{"session.js", "typing.js", "terminal.js", "patch.js", "live.js", "companion-motion.js", "companion-pose.js", "companion-clips.js", "companion-director.js", "companion-reach.js", "companion3d.js", "companion.js", "chat.js", "lead_message.js", "companion_talk.js", "enlarge.js", "workspace.js"}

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

	Character CompanionCharacter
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

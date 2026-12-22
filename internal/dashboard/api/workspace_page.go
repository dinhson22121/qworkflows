package api

import (
	"net/http"
	"regexp"

	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

var agentIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

func (h workspaceHandler) workspace(w http.ResponseWriter, r *http.Request) {
	selected := validAgentID(r.URL.Query().Get(queryAgent))
	now := h.deps.Now()
	ws := h.deps.Workspace.Execute(selected, now)
	page := web.NewPage(h.deps.Bundle, r, wsKeyTitle, workspaceBodyClass, workspaceScripts...).WithNav("workspace")
	h.deps.Renderer.Render(w, http.StatusOK, workspaceTemplate, newWorkspaceView(page, ws, now))
}

func validAgentID(raw string) string {
	if agentIDPattern.MatchString(raw) {
		return raw
	}
	return ""
}

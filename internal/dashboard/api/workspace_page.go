package api

import (
	"net/http"
	"regexp"

	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

var agentIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

func (h workspaceHandler) workspace(w http.ResponseWriter, r *http.Request) {
	selected := validAgentID(r.URL.Query().Get(queryAgent))
	ws := h.deps.Workspace.Execute(selected, h.deps.Now())
	page := web.NewPage(h.deps.Bundle, r, wsKeyTitle, workspaceBodyClass, workspaceScripts...)
	h.deps.Renderer.Render(w, http.StatusOK, workspaceTemplate, newWorkspaceView(page, ws))
}

func validAgentID(raw string) string {
	if agentIDPattern.MatchString(raw) {
		return raw
	}
	return ""
}

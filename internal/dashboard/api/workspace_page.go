package api

import (
	"log"
	"net/http"
	"regexp"

	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

var agentIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

func (h workspaceHandler) workspace(w http.ResponseWriter, r *http.Request) {
	leadParam := r.URL.Query().Get(queryLead)
	selected := validAgentID(r.URL.Query().Get(queryAgent))
	forceAgent := leadParam == "" && selected != ""
	now := h.deps.Now()
	page := web.NewPage(h.deps.Bundle, r, wsKeyTitle, workspaceBodyClass, workspaceScripts...).WithNav("workspace")
	var chat ChatPanelResult
	if h.deps.Chat != nil {
		var err error
		chat, err = h.deps.Chat.RenderPanel(r, page, leadParam, forceAgent)
		if err != nil {
			log.Printf("workspace chat panel: %v", err)
		}
	}
	ws := h.deps.Workspace.Execute(selected, now)
	h.deps.Renderer.Render(w, http.StatusOK, workspaceTemplate, newWorkspaceView(page, ws, now, chat))
}

func validAgentID(raw string) string {
	if agentIDPattern.MatchString(raw) {
		return raw
	}
	return ""
}

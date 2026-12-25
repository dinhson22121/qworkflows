package api

import (
	"net/http"
	"net/url"
	"regexp"

	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

var agentIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

func (h workspaceHandler) workspace(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	if target, ok := legacyRedirect(query); ok {
		http.Redirect(w, r, target, http.StatusSeeOther)
		return
	}
	request := PanelRequest{Lead: query.Get(queryLead), Agent: validAgentID(query.Get(queryAgent)), New: query.Get(queryNew) == "1"}
	now := h.deps.Now()
	page := web.NewPage(h.deps.Bundle, r, wsKeyTitle, workspaceBodyClass, workspaceScripts...).WithNav(navWorkspace)
	var chat ChatPanelResult
	if h.deps.Chat != nil {
		chat = h.deps.Chat.Index(r)
	}
	ws := h.deps.Workspace.Execute(request.Agent, now)
	request.Fallback = ws.TerminalID
	panel := h.panel(r, page, request)
	view := newWorkspaceView(page, ws, chat, panel.AgentID)
	view.Panel = panelViews(page, h.deps.Renderer, panel, ws.Focus(panel.AgentID, now), chat, now)
	h.deps.Renderer.Render(w, http.StatusOK, workspaceTemplate, view)
}

func (h workspaceHandler) panel(r *http.Request, page web.Page, request PanelRequest) PanelResult {
	if h.deps.Panel == nil {
		return fallbackPanel(page, request)
	}
	return h.deps.Panel.Panel(r, page, request)
}

func legacyRedirect(query url.Values) (string, bool) {
	if query.Get(queryPanel) != panelChat {
		return "", false
	}
	for _, key := range []string{queryLead, queryNew, queryAgent} {
		if value := query.Get(key); value != "" {
			return workspacePath + "?" + key + "=" + url.QueryEscape(value), true
		}
	}
	return workspacePath, true
}

func validAgentID(raw string) string {
	if agentIDPattern.MatchString(raw) {
		return raw
	}
	return ""
}

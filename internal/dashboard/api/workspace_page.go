package api

import (
	"net/http"
	"net/url"
	"regexp"

	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

var agentIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

func (h workspaceHandler) workspace(w http.ResponseWriter, r *http.Request) {
	if target, ok := chatRedirect(r.URL.Query()); ok {
		http.Redirect(w, r, target, http.StatusSeeOther)
		return
	}
	selected := validAgentID(r.URL.Query().Get(queryAgent))
	now := h.deps.Now()
	page := web.NewPage(h.deps.Bundle, r, wsKeyTitle, workspaceBodyClass, workspaceScripts...).WithNav(navWorkspace)
	var leads ChatPanelResult
	if h.deps.Chat != nil {
		leads = h.deps.Chat.Index(r)
	}
	ws := h.deps.Workspace.Execute(selected, now)
	h.deps.Renderer.Render(w, http.StatusOK, workspaceTemplate, newWorkspaceView(page, ws, now, leads, selected != ""))
}

// chatRedirect sends the old /workspace?panel=chat links and lead links to the Chat page.
func chatRedirect(query url.Values) (string, bool) {
	if lead := query.Get(queryLead); lead != "" {
		return chatPath + "?" + queryLead + "=" + url.QueryEscape(lead), true
	}
	if query.Get(queryNew) == "1" {
		return chatPath + "?" + queryNew + "=1", true
	}
	if query.Get(queryPanel) != panelChat {
		return "", false
	}
	if agent := query.Get(queryAgent); agent != "" {
		return chatPath + "?" + queryAgent + "=" + url.QueryEscape(agent), true
	}
	return chatPath, true
}

func validAgentID(raw string) string {
	if agentIDPattern.MatchString(raw) {
		return raw
	}
	return ""
}

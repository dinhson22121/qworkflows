package api

import (
	"log"
	"net/http"
	"regexp"

	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

var agentIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

const (
	navWorkspace = "workspace"
	navChat      = "chat"
)

func (h workspaceHandler) workspace(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	leadParam := query.Get(queryLead)
	selected := validAgentID(query.Get(queryAgent))
	panel := panelFor(query.Get(queryPanel), leadParam, selected)
	now := h.deps.Now()
	page := web.NewPage(h.deps.Bundle, r, wsKeyTitle, workspaceBodyClass, workspaceScripts...).WithNav(panel.nav())
	var chat ChatPanelResult
	if h.deps.Chat != nil {
		var err error
		chat, err = h.deps.Chat.RenderPanel(r, page, leadParam, panel.terminal)
		if err != nil {
			log.Printf("workspace chat panel: %v", err)
		}
	}
	ws := h.deps.Workspace.Execute(selected, now)
	h.deps.Renderer.Render(w, http.StatusOK, workspaceTemplate, newWorkspaceView(page, ws, now, chat, panel))
}

type panelState struct {
	open     bool
	chat     bool
	terminal bool
}

func panelFor(panelParam, leadParam, agentParam string) panelState {
	terminal := agentParam != "" && leadParam == ""
	open := panelParam == panelChat || leadParam != "" || agentParam != ""
	return panelState{open: open, chat: open && !terminal, terminal: terminal}
}

func (p panelState) nav() string {
	if p.chat {
		return navChat
	}
	return navWorkspace
}

func validAgentID(raw string) string {
	if agentIDPattern.MatchString(raw) {
		return raw
	}
	return ""
}

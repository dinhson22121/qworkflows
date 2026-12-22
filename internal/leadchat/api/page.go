package api

import (
	"net/http"

	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	queryLead     = "lead"
	chatTemplate  = "chat.html"
	chatBodyClass = "chat-body"
	chatTitleKey  = "chat.title"
)

var chatScripts = []string{"typing.js", "chat.js"}

func (h handler) page(w http.ResponseWriter, r *http.Request, user string) {
	selectedID := r.URL.Query().Get(queryLead)
	if !validLeadID(selectedID) {
		selectedID = ""
	}
	page := web.NewPage(h.deps.Bundle, r, chatTitleKey, chatBodyClass, chatScripts...).WithNav("chat")
	data := h.pageData(user, selectedID)
	h.deps.Renderer.Render(w, http.StatusOK, chatTemplate, newChatPageView(page, h.deps.Redact, data))
}

func (h handler) pageData(user, selectedID string) pageData {
	projects, models := h.deps.Projects.Execute()
	return pageData{
		sessions:   h.deps.List.Execute(user),
		terminals:  h.deps.Terminal.Execute(h.deps.Now()),
		projects:   projects,
		models:     models,
		audit:      h.deps.Audit.Execute(user, recentAuditFetch),
		selectedID: selectedID,
	}
}

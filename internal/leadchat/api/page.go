package api

import (
	"html/template"
	"net/http"
	"regexp"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	queryLead     = "lead"
	queryAgent    = "agent"
	queryNew      = "new"
	queryThreads  = "threads"
	chatTemplate  = "chat.html"
	chatBodyClass = "chat-body"
	chatTitleKey  = "chat.page.title"
	navChat       = "chat"
	recentLimit   = 30
)

var (
	// chat_page.js runs before companion.js so it can hold the card back while the context column is hidden.
	chatScripts  = []string{"typing.js", "terminal.js", "chat.js", "companion3d.js", "chat_page.js", "companion.js"}
	agentIDRegex = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)
)

type pageData struct {
	now        time.Time
	sessions   []application.SessionInfo
	recorded   []application.RecordedAgent
	projects   []domain.Project
	models     []string
	audit      application.AuditPage
	selectedID string
	agent      *application.RecordedAgent
	showNew    bool
}

func (h handler) chatPage(w http.ResponseWriter, r *http.Request, user string) {
	query := r.URL.Query()
	now := h.deps.Now()
	page := web.NewPage(h.deps.Bundle, r, chatTitleKey, chatBodyClass, chatScripts...).WithNav(navChat)
	listOnly := query.Get(queryThreads) == "1"
	data := h.selection(user, query.Get(queryLead), query.Get(queryAgent), query.Get(queryNew) == "1", listOnly, now)
	projects, models := h.deps.Projects.Execute()
	data.projects = projects
	data.models = models
	if data.selectedID != "" {
		data.audit = h.deps.Audit.Execute(user, recentAuditFetch)
	}
	view := newChatPageView(page, h.deps.Redact, data)
	view.CompanionHTML = h.companionCard(r, page)
	h.deps.Renderer.Render(w, http.StatusOK, chatTemplate, view)
}

// selection picks what the conversation column shows; listOnly (the phone "Threads" view) shows none.
func (h handler) selection(user, leadParam, agentParam string, showNew, listOnly bool, now time.Time) pageData {
	sessions := h.deps.List.Execute(user)
	data := pageData{now: now, sessions: sessions, showNew: showNew, recorded: h.deps.Agents.Recent(now)}
	agentID := validAgentID(agentParam)
	if leadID, ok := cliSessionMap(sessions)[agentID]; ok && leadParam == "" {
		leadParam, agentID = leadID, ""
	}
	data.selectedID = resolveSelectedLead(sessions, leadParam, agentID != "" || showNew || listOnly)
	if data.selectedID == "" && agentID != "" && !listOnly {
		if agent, found := h.deps.Agents.Find(agentID, now); found {
			data.agent = &agent
		}
	}
	return data
}

func (h handler) companionCard(r *http.Request, page web.Page) template.HTML {
	if h.deps.Companion == nil {
		return ""
	}
	card, err := h.deps.Companion.Render(r, page)
	logFailure("companion card", err)
	return card
}

func validAgentID(raw string) string {
	if agentIDRegex.MatchString(raw) {
		return raw
	}
	return ""
}

func resolveSelectedLead(sessions []application.SessionInfo, requested string, forceNone bool) string {
	if forceNone {
		return ""
	}
	if requested != "" {
		if validLeadID(requested) {
			if _, ok := findSession(sessions, requested); ok {
				return requested
			}
		}
		return ""
	}
	if waiting, ok := newestLead(sessions, isWaiting); ok {
		return waiting.ID
	}
	if newest, ok := newestLead(sessions, isActive); ok {
		return newest.ID
	}
	return ""
}

func isWaiting(s application.SessionInfo) bool { return s.State == domain.StateWaitingApproval }

func isActive(s application.SessionInfo) bool { return s.State != domain.StateStopped }

func newestLead(sessions []application.SessionInfo, keep func(application.SessionInfo) bool) (application.SessionInfo, bool) {
	var best application.SessionInfo
	found := false
	for _, s := range sessions {
		if keep(s) && (!found || s.StartedAt.After(best.StartedAt)) {
			best = s
			found = true
		}
	}
	return best, found
}

func findSession(sessions []application.SessionInfo, id string) (application.SessionInfo, bool) {
	if id == "" {
		return application.SessionInfo{}, false
	}
	for _, s := range sessions {
		if s.ID == id {
			return s, true
		}
	}
	return application.SessionInfo{}, false
}

func cliWaitingMap(sessions []application.SessionInfo) map[string]bool {
	out := make(map[string]bool)
	for _, s := range sessions {
		if s.CLISessionID != "" && isWaiting(s) {
			out[s.CLISessionID] = true
		}
	}
	return out
}

func cliSessionMap(sessions []application.SessionInfo) map[string]string {
	out := make(map[string]string, len(sessions))
	for _, s := range sessions {
		if s.CLISessionID != "" {
			out[s.CLISessionID] = s.ID
		}
	}
	return out
}

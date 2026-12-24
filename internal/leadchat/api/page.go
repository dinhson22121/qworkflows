package api

import (
	"html/template"
	"net/http"
	"net/url"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	queryLead             = "lead"
	workspaceRedirect     = "/workspace"
	queryPanel            = "panel"
	panelChat             = "chat"
	chatPanelFragment     = "chat_panel"
	chatHeadFragment      = "chat_panel_head"
	chatNewButtonFragment = "chat_new_button"
	chatStartFormFragment = "chat_start_form"
)

type PanelResult struct {
	HTML             template.HTML
	HeadHTML         template.HTML
	NewButtonHTML    template.HTML
	StartFormHTML    template.HTML
	Labels           string
	HasLeads         bool
	HasSelectedLead  bool
	SelectedLeadID   string
	LeadByCLISession map[string]string
	WaitingCLI       map[string]bool
}

type Panel struct {
	h handler
}

func NewPanel(deps Deps) Panel {
	return Panel{h: handler{deps: withDefaults(deps)}}
}

func (p Panel) RenderPanel(r *http.Request, page web.Page, leadID string, forceAgent bool) (PanelResult, error) {
	user := p.h.userOf(r)
	if user == "" {
		return PanelResult{}, nil
	}
	sessions := p.h.deps.List.Execute(user)
	leadByCLI := cliSessionMap(sessions)
	waitingCLI := cliWaitingMap(sessions)
	selectedID := resolveSelectedLead(sessions, leadID, forceAgent)
	projects, models := p.h.deps.Projects.Execute()
	data := pageData{
		sessions:   sessions,
		projects:   projects,
		models:     models,
		selectedID: selectedID,
	}
	if selectedID != "" {
		data.audit = p.h.deps.Audit.Execute(user, recentAuditFetch)
		view := newChatPageView(page, p.h.deps.Redact, data)
		html, err := p.h.deps.Renderer.RenderFragment(chatPanelFragment, view)
		if err != nil {
			return PanelResult{}, err
		}
		return PanelResult{
			HTML:             html,
			HasLeads:         len(sessions) > 0,
			HasSelectedLead:  true,
			SelectedLeadID:   selectedID,
			LeadByCLISession: leadByCLI,
			WaitingCLI:       waitingCLI,
		}, nil
	}
	view := newChatPageView(page, p.h.deps.Redact, data)
	if len(sessions) > 0 {
		headHTML, err := p.h.deps.Renderer.RenderFragment(chatHeadFragment, view)
		if err != nil {
			return PanelResult{}, err
		}
		return PanelResult{
			HeadHTML:         headHTML,
			Labels:           view.Labels,
			HasLeads:         true,
			LeadByCLISession: leadByCLI,
			WaitingCLI:       waitingCLI,
		}, nil
	}
	buttonHTML, err := p.h.deps.Renderer.RenderFragment(chatNewButtonFragment, view)
	if err != nil {
		return PanelResult{}, err
	}
	formHTML, err := p.h.deps.Renderer.RenderFragment(chatStartFormFragment, view)
	if err != nil {
		return PanelResult{}, err
	}
	return PanelResult{
		NewButtonHTML:    buttonHTML,
		StartFormHTML:    formHTML,
		Labels:           view.Labels,
		LeadByCLISession: leadByCLI,
		WaitingCLI:       waitingCLI,
	}, nil
}

func (h handler) redirectToWorkspace(w http.ResponseWriter, r *http.Request, _ string) {
	target := workspaceRedirect + "?" + queryPanel + "=" + panelChat
	if leadID := r.URL.Query().Get(queryLead); validLeadID(leadID) {
		target += "&" + queryLead + "=" + url.QueryEscape(leadID)
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func resolveSelectedLead(sessions []application.SessionInfo, requested string, forceAgent bool) string {
	if forceAgent {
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

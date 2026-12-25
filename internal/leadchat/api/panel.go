package api

import (
	"cmp"
	"html/template"
	"net/http"
	"slices"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	fragmentConversation = "chat-conversation"
	fragmentLeadTools    = "chat-lead-tools"
	panelLeadHref        = "/workspace?lead="
	panelNewHref         = "/workspace?new=1"
	keyPanelReadOnly     = "ws.panel.read_only"
)

type PanelQuery struct {
	Lead     string
	Agent    string
	Fallback string
	New      bool
}

type PanelContent struct {
	Mode    string
	Title   string
	LeadID  string
	AgentID string
	Tools   template.HTML
	Body    func(footer template.HTML) template.HTML
}

type Panel struct {
	h handler
}

func NewPanel(deps Deps) Panel {
	return Panel{h: handler{deps: withDefaults(deps)}}
}

func (p Panel) Content(r *http.Request, page web.Page, query PanelQuery) PanelContent {
	user := p.h.userOf(r)
	if user == "" {
		return PanelContent{Mode: modeEmpty, Title: page.T("ws.panel.none")}
	}
	data := p.h.panelData(user, query)
	body := conversationBody{
		Conversation: conversationFor(page, data),
		T:            page.T,
		Labels:       chatLabelsJSON(page),
		MaxLength:    application.MaxMessageRunes,
		LeadHref:     panelLeadHref,
	}
	content := panelContent(page, data, body.Conversation)
	if content.Mode == modeAgent {
		body.Conversation.ViewOnlyNote, body.NewHref = page.T(keyPanelReadOnly), panelNewHref
	}
	if content.Mode == modeLead {
		content.Tools = p.h.fragment(fragmentLeadTools, body)
	}
	content.Body = func(footer template.HTML) template.HTML {
		body.Footer = footer
		return p.h.fragment(fragmentConversation, body)
	}
	return content
}

func (h handler) panelData(user string, query PanelQuery) pageData {
	now := h.deps.Now()
	if query.Lead == "" && query.Agent == "" && !query.New && !slices.ContainsFunc(h.deps.List.Execute(user), isWaiting) {
		query.Agent = query.Fallback
	}
	data := h.selection(user, query.Lead, query.Agent, query.New, false, now)
	data.projects, data.models = h.deps.Projects.Execute()
	return data
}

func panelContent(page web.Page, data pageData, conversation conversationView) PanelContent {
	content := PanelContent{Mode: conversation.Mode, Title: conversation.Title}
	switch conversation.Mode {
	case modeLead:
		info, _ := findSession(data.sessions, data.selectedID)
		content.LeadID, content.AgentID = info.ID, info.CLISessionID
	case modeAgent:
		content.AgentID, content.Title = conversation.ID, panelAgentTitle(page, *data.agent)
	case modeEmpty:
		content.Title = page.T("ws.panel.none")
	}
	return content
}

func panelAgentTitle(page web.Page, agent application.RecordedAgent) string {
	model := modelOrStarting(page, agent.Model)
	if agent.ParentID == "" {
		return page.T("chat.page.lead_title", model)
	}
	return cmp.Or(agent.AgentType, agent.Project) + " · " + model
}

func (h handler) fragment(name string, data any) template.HTML {
	html, err := h.deps.Renderer.RenderFragment(name, data)
	logFailure("panel "+name, err)
	return html
}

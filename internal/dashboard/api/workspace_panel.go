package api

import (
	"html/template"
	"log"
	"net/http"
	"net/url"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	panelModeLead      = "lead"
	panelModeAgent     = "agent"
	panelModeNew       = "new"
	panelModeEmpty     = "empty"
	fragmentLastLine   = "ws-last-line"
	keyPanelReadOnly   = "ws.panel.read_only"
	keyPanelNewTitle   = "chat.new.heading"
	keyPanelEmptyTitle = "ws.panel.none"
)

type PanelRequest struct {
	Lead     string
	Agent    string
	Fallback string
	New      bool
}

type PanelResult struct {
	Mode    string
	Title   string
	LeadID  string
	AgentID string
	Tools   template.HTML
	Body    func(footer template.HTML) template.HTML
}

type PanelSource interface {
	Panel(r *http.Request, page web.Page, request PanelRequest) PanelResult
}

type panelView struct {
	Mode      string
	Title     string
	Address   string
	AgentID   string
	OpenHref  string
	Status    activityView
	Tone      string
	Tools     template.HTML
	Body      template.HTML
	Count     int
	Feed      []feedView
	Delegated []delegatedView
	Console   []consoleLineView
	LastLine  string
}

type delegatedView struct {
	Href string
	Type string
	Text string
}

func panelViews(page web.Page, renderer *web.Renderer, panel PanelResult, focus application.Focus, chat ChatPanelResult, now time.Time) panelView {
	view := panelView{
		Mode:      panel.Mode,
		Title:     panel.Title,
		Address:   panelAddress(panel),
		AgentID:   panel.AgentID,
		OpenHref:  openSeveralHref(panel),
		Tools:     panel.Tools,
		Count:     len(focus.Feed),
		Feed:      feedViews(page, focus.Feed, now),
		Delegated: delegatedViews(page, focus.Delegated),
		Console:   consoleViews(page, focus.Console),
	}
	if focus.Found && focus.Running && panel.Mode == panelModeAgent {
		view.Status = activityOf(page, focus.Activity, now)
		view.Tone = activityTone(focus.Activity.Kind)
	}
	if chat.WaitingCLI[panel.AgentID] && panel.Mode == panelModeAgent {
		view.Status.Label, view.Tone = page.T(keyActivityPrefix+activityWait), toneThinking
	}
	if len(view.Console) > 0 {
		view.LastLine = view.Console[len(view.Console)-1].Text
	}
	view.Body = panelBody(renderer, page, panel, view.LastLine)
	return view
}

func panelBody(renderer *web.Renderer, page web.Page, panel PanelResult, lastLine string) template.HTML {
	if panel.Body == nil {
		return ""
	}
	footer, err := renderer.RenderFragment(fragmentLastLine, struct {
		Text   string
		Expand string
	}{lastLine, page.T("ws.panel.expand_console")})
	if err != nil {
		log.Printf("workspace last line: %v", err)
	}
	return panel.Body(footer)
}

func panelAddress(panel PanelResult) string {
	switch {
	case panel.Mode == panelModeLead:
		return workspacePath + "?" + queryLead + "=" + url.QueryEscape(panel.LeadID)
	case panel.Mode == panelModeAgent:
		return agentSelectHref(panel.AgentID)
	case panel.Mode == panelModeNew:
		return workspacePath + "?" + queryNew + "=1"
	}
	return ""
}

func openSeveralHref(panel PanelResult) string {
	switch panel.Mode {
	case panelModeLead:
		return chatPath + "?" + queryLead + "=" + url.QueryEscape(panel.LeadID)
	case panelModeAgent:
		return chatPath + "?" + queryAgent + "=" + url.QueryEscape(panel.AgentID)
	}
	return chatPath
}

func delegatedViews(page web.Page, work []application.DelegatedWork) []delegatedView {
	views := make([]delegatedView, 0, len(work))
	for _, item := range work {
		views = append(views, delegatedView{Href: agentSelectHref(item.ID), Type: typeLabel(page, item.Type), Text: item.Text})
	}
	return views
}

func fallbackPanel(page web.Page, request PanelRequest) PanelResult {
	agent := firstNonEmpty(request.Agent, request.Fallback)
	switch {
	case request.New:
		return PanelResult{Mode: panelModeNew, Title: page.T(keyPanelNewTitle)}
	case agent != "":
		return PanelResult{Mode: panelModeAgent, Title: agent, AgentID: agent}
	}
	return PanelResult{Mode: panelModeEmpty, Title: page.T(keyPanelEmptyTitle)}
}

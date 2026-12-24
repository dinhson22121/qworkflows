package api

import (
	"html/template"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

type workspaceView struct {
	web.Page
	Languages        []languageOption
	KPIs             []workspaceKPIView
	RunningNote      string
	Agents           []workspaceAgentView
	Graph            workspaceGraphView
	Legend           []legendItem
	Feed             []feedView
	Models           []workspaceModelView
	TotalTokens      string
	TotalTokensTitle string
	TotalCost        string
	Terminal         workspaceTerminalView
	Chat             workspaceChatView
}

type workspaceChatView struct {
	Enabled       bool
	Active        bool
	HasLeads      bool
	HTML          template.HTML
	HeadHTML      template.HTML
	NewButtonHTML template.HTML
	StartFormHTML template.HTML
	Labels        string
}

type workspaceTerminalView struct {
	Active           bool
	ID               string
	Title            string
	Family           string
	ModelID          string
	MessagesURL      string
	StreamURL        string
	LabelLines       string
	LabelRunning     string
	LabelResultError string
}

func newWorkspaceView(page web.Page, ws application.Workspace, now time.Time, chat ChatPanelResult) workspaceView {
	var terminal workspaceTerminalView
	if !chat.HasSelectedLead {
		terminal = workspaceTerminalFor(page, ws)
	}
	return workspaceView{
		Page:             page,
		Languages:        languageOptions(page),
		KPIs:             workspaceKPIViews(page, ws),
		RunningNote:      page.T(wsKeyKPIRunningNote, page.Count(ws.KPIs.Leads, keyCountLeadOne, keyCountLeadOther), page.Count(ws.KPIs.Subagents, keyCountSubOne, keyCountSubOther)),
		Agents:           workspaceAgentViews(page, ws.Agents, now, chat.LeadByCLISession, chat.SelectedLeadID),
		Graph:            workspaceGraphViews(page, ws.Graph),
		Legend:           workspaceLegend(ws.Models),
		Feed:             feedViews(page, ws.Feed, now),
		Models:           workspaceModelViews(page, ws.Models),
		TotalTokens:      page.Compact(ws.TotalTokens),
		TotalTokensTitle: page.Num(ws.TotalTokens),
		TotalCost:        page.Money(ws.TotalCost),
		Terminal:         terminal,
		Chat: workspaceChatView{
			Enabled:       chat.HasSelectedLead || chat.HeadHTML != "" || chat.NewButtonHTML != "",
			Active:        chat.HasSelectedLead,
			HasLeads:      chat.HasLeads,
			HTML:          chat.HTML,
			HeadHTML:      chat.HeadHTML,
			NewButtonHTML: chat.NewButtonHTML,
			StartFormHTML: chat.StartFormHTML,
			Labels:        chat.Labels,
		},
	}
}

func workspaceLegend(models []application.ModelUsage) []legendItem {
	items := make([]legendItem, 0, len(models))
	for _, m := range models {
		items = append(items, legendItem{
			DotClass: "ws-dot " + backgroundClass(m.Family),
			Label:    familyLabel(m.Family),
		})
	}
	return items
}

func workspaceTerminalFor(page web.Page, ws application.Workspace) workspaceTerminalView {
	if ws.SelectedID == "" {
		return workspaceTerminalView{}
	}
	terminal := workspaceTerminalView{
		Active:           true,
		ID:               ws.SelectedID,
		Title:            ws.SelectedID,
		MessagesURL:      messagesURL(ws.SelectedID),
		StreamURL:        streamURL(ws.SelectedID),
		LabelLines:       page.T("terminal.lines"),
		LabelRunning:     page.T("terminal.running"),
		LabelResultError: page.T("terminal.error"),
	}
	if agent, ok := findWorkspaceAgent(ws.Agents, ws.SelectedID); ok {
		terminal.Title = page.T(wsKeyChatTitle, typeLabel(page, agent.Type))
		terminal.Family = agentModelLabel(page, agent.Model, agent.Family)
		terminal.ModelID = agent.Model
	}
	return terminal
}

func findWorkspaceAgent(agents []application.WorkspaceAgent, id string) (application.WorkspaceAgent, bool) {
	for _, agent := range agents {
		if agent.ID == id {
			return agent, true
		}
	}
	return application.WorkspaceAgent{}, false
}

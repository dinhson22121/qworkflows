package api

import (
	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

type workspaceView struct {
	web.Page
	Languages   []languageOption
	KPIs        []workspaceKPIView
	Running     int
	Agents      []workspaceAgentView
	Graph       workspaceGraphView
	Feed        []feedView
	Models      []workspaceModelView
	TotalTokens string
	TotalCost   string
	Terminal    workspaceTerminalView
}

type workspaceTerminalView struct {
	Active           bool
	ID               string
	Title            string
	Family           string
	MessagesURL      string
	StreamURL        string
	LabelLines       string
	LabelRunning     string
	LabelResultError string
}

func newWorkspaceView(page web.Page, ws application.Workspace) workspaceView {
	return workspaceView{
		Page:        page,
		Languages:   languageOptions(page),
		KPIs:        workspaceKPIViews(page, ws),
		Running:     ws.KPIs.RunningAgents,
		Agents:      workspaceAgentViews(page, ws.Agents),
		Graph:       workspaceGraphViews(page, ws.Graph),
		Feed:        feedViews(page, ws.Feed),
		Models:      workspaceModelViews(page, ws.Models),
		TotalTokens: page.Num(ws.TotalTokens),
		TotalCost:   page.Money(ws.TotalCost),
		Terminal:    workspaceTerminalFor(page, ws),
	}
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
		terminal.Title = page.T(wsKeyChatTitle, teamLabel(page, agent.Team), agent.Type)
		terminal.Family = familyLabel(agent.Family)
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

package api

import (
	"html/template"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

type workspaceView struct {
	web.Page
	Head             workspaceHeadView
	RunningNote      string
	Agents           []workspaceAgentView
	Graph            workspaceGraphView
	Companion        companionView
	ShowSide         bool
	Feed             []feedView
	Console          []consoleLineView
	Filters          workspaceFilters
	TerminalHref     string
	TerminalDisabled bool
	PanelOpen        bool
	Chat             workspaceChatView
	Terminal         workspaceTerminalView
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

const shortIDRunes = 8

type workspaceTerminalView struct {
	Active           bool
	ID               string
	ShortID          string
	Title            string
	Family           string
	ModelID          string
	MessagesURL      string
	StreamURL        string
	LabelLines       string
	LabelRunning     string
	LabelResultError string
}

type filterOption struct {
	Value string
	Label string
}

type workspaceFilters struct {
	Statuses []filterOption
	Families []filterOption
}

func newWorkspaceView(page web.Page, ws application.Workspace, now time.Time, chat ChatPanelResult, panel panelState) workspaceView {
	var terminal workspaceTerminalView
	if panel.open && !chat.HasSelectedLead {
		terminal = workspaceTerminalFor(page, ws)
	}
	view := workspaceView{
		Page:        page,
		Head:        workspaceHeadViews(page, ws),
		RunningNote: page.T(wsKeyKPIRunningNote, ws.KPIs.RunningAgents, page.Count(ws.KPIs.Leads, keyCountLeadOne, keyCountLeadOther), page.Count(ws.KPIs.Subagents, keyCountSubOne, keyCountSubOther)),
		Agents:      workspaceAgentViews(page, ws.Agents, now, chat, chatChoice{open: panel.open, selectedLeadID: chat.SelectedLeadID}),
		Graph:       workspaceGraphViews(page, ws.Graph, chat),
		ShowSide:    !panel.open,
		Filters:     workspaceFilterOptions(page),
		PanelOpen:   panel.open,
		Terminal:    terminal,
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
	if !panel.open {
		view.Companion = companionViewFor(page, ws.Companion, chat)
		view.Feed = feedViews(page, ws.Feed, now)
		view.Console = consoleViews(page, ws.Console)
	}
	view.TerminalHref, view.TerminalDisabled = terminalButton(ws.TerminalID, panel.open)
	return view
}

func terminalButton(terminalID string, open bool) (string, bool) {
	if open {
		return workspacePath, false
	}
	if terminalID == "" {
		return "", true
	}
	return agentSelectHref(terminalID), false
}

func workspaceTerminalFor(page web.Page, ws application.Workspace) workspaceTerminalView {
	if ws.SelectedID == "" {
		return workspaceTerminalView{}
	}
	terminal := workspaceTerminalView{
		Active:           true,
		ID:               ws.SelectedID,
		ShortID:          shortSessionID(ws.SelectedID),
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

func shortSessionID(id string) string {
	runes := []rune(id)
	if len(runes) <= shortIDRunes {
		return id
	}
	return string(runes[:shortIDRunes])
}

func findWorkspaceAgent(agents []application.WorkspaceAgent, id string) (application.WorkspaceAgent, bool) {
	for _, agent := range agents {
		if agent.ID == id {
			return agent, true
		}
	}
	return application.WorkspaceAgent{}, false
}

func workspaceFilterOptions(page web.Page) workspaceFilters {
	statuses := []filterOption{{Value: toneWorking, Label: page.T(wsKeyFilterTone + toneWorking)}, {Value: toneThinking, Label: page.T(wsKeyFilterTone + toneThinking)}, {Value: toneReplied, Label: page.T(wsKeyFilterTone + toneReplied)}}
	families := make([]filterOption, 0, len(filterFamilies))
	for _, family := range filterFamilies {
		families = append(families, filterOption{Value: family, Label: familyLabel(family)})
	}
	return workspaceFilters{Statuses: statuses, Families: families}
}

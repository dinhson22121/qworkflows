package api

import (
	"net/url"
	"strings"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

type historySelectOption struct {
	Value    string
	Label    string
	Selected bool
}

type historyAgentView struct {
	ID            string
	ParentGroupID string
	SelectHref    string
	ChatHref      string
	Selected      bool
	Matched       bool
	IsLead        bool
	Task          string
	Project       string
	AgentModel    string
	ModelTitle    string
	Source        string
	Status        string
	StatusClass   string
	Duration      string
	Tokens        string
	TokensTitle   string
	Cost          string
	Unpriced      bool
	CostTitle     string
}

type historyGroupView struct {
	ID              string
	IsGroup         bool
	Open            bool
	Selected        bool
	ToggleHref      string
	SelectHref      string
	Task            string
	Subline         string
	Ticket          string
	AgentCountLabel string
	AgentModel      string
	ModelTitle      string
	Source          string
	Status          string
	StatusClass     string
	Duration        string
	Tokens          string
	TokensTitle     string
	Cost            string
	Unpriced        bool
	CostTitle       string
	Agents          []historyAgentView
}

type historyInspectorAgentView struct {
	ID          string
	SelectHref  string
	ChatHref    string
	Type        string
	Model       string
	Status      string
	StatusClass string
	Tokens      string
	Cost        string
	Unpriced    bool
}

type historyInspectorView struct {
	IsGroup           bool
	Explicit          bool
	CloseHref         string
	Heading           string
	Task              string
	Project           string
	Status            string
	StatusClass       string
	Agent             string
	Model             string
	ModelTitle        string
	Source            string
	Branch            string
	Ticket            string
	LastActivity      string
	Duration          string
	TokensTotal       string
	TokensTotalTitle  string
	TokensInput       string
	TokensInputTitle  string
	TokensOutput      string
	TokensOutputTitle string
	TokensCache       string
	TokensCacheTitle  string
	Cost              string
	Unpriced          bool
	CostTitle         string
	PricedPartNote    string
	ChatHref          string
	SessionID         string
	Agents            []historyInspectorAgentView
}

type historyView struct {
	web.Page
	Query              string
	HasFilters         bool
	ExportHref         string
	TotalSessionsLabel string
	Statuses           []historySelectOption
	Types              []historySelectOption
	Models             []historySelectOption
	Sources            []historySelectOption
	Projects           []historySelectOption
	Groups             []historyGroupView
	Inspector          *historyInspectorView
	TotalSessions      int
	TotalGroups        int
	ShownGroups        int
	HasMore            bool
	ShowMoreHref       string
	ShowingLabel       string
}

func newHistoryView(page web.Page, data application.HistoryPage) historyView {
	f := data.Filter
	selectedID := selectedIDOf(data.Selected)
	showMoreHref := ""
	if data.HasMore {
		showMoreHref = historyHref(f, f.Selected, data.NextLimit, f.Open)
	}
	return historyView{
		Page:               page,
		Query:              f.Query,
		HasFilters:         hasHistoryFilters(f),
		ExportHref:         historyExportHref(f),
		TotalSessionsLabel: page.Count(data.TotalSessions, "history.sessions.one", "history.sessions.other"),
		Statuses:           historyStatusOptions(page, f.Status),
		Types:              historyTypeOptions(page, data.Types, f.Type),
		Models:             historyModelOptions(page, data.Models, f.Model),
		Sources:            historySourceOptions(page, data.Sources, f.Source),
		Projects:           historyProjectOptions(page, data.Projects, f.Project),
		Groups:             historyGroupViews(page, data.Groups, f, selectedID),
		Inspector:          historyInspectorOf(page, data.Selected, f),
		TotalSessions:      data.TotalSessions,
		TotalGroups:        data.TotalGroups,
		ShownGroups:        data.ShownGroups,
		HasMore:            data.HasMore,
		ShowMoreHref:       showMoreHref,
		ShowingLabel:       page.T("history.showing", data.ShownGroups, data.TotalGroups),
	}
}

func hasHistoryFilters(f application.HistoryFilter) bool {
	return f.Query != "" || f.Status != "" || f.Type != "" || f.Model != "" || f.Source != "" || f.Project != ""
}

func selectedIDOf(sel *application.HistorySelection) string {
	if sel == nil {
		return ""
	}
	if sel.IsGroup {
		return sel.Group.ID
	}
	return sel.Agent.ID
}

func historyStatusOptions(page web.Page, selected string) []historySelectOption {
	return []historySelectOption{
		{Value: "", Label: page.T("history.filter.all_statuses"), Selected: selected == ""},
		{Value: agentsapp.StatusRunning, Label: page.T(keyStatusRunning), Selected: selected == agentsapp.StatusRunning},
		{Value: agentsapp.StatusFinished, Label: page.T(keyStatusFinished), Selected: selected == agentsapp.StatusFinished},
	}
}

func historyTypeOptions(page web.Page, types []string, selected string) []historySelectOption {
	opts := make([]historySelectOption, 0, len(types)+1)
	opts = append(opts, historySelectOption{Value: "", Label: page.T("history.filter.all_types"), Selected: selected == ""})
	for _, kind := range types {
		opts = append(opts, historySelectOption{Value: kind, Label: typeLabel(page, kind), Selected: selected == kind})
	}
	return opts
}

func historyModelOptions(page web.Page, models []string, selected string) []historySelectOption {
	opts := make([]historySelectOption, 0, len(models)+1)
	opts = append(opts, historySelectOption{Value: "", Label: page.T("history.filter.all_models"), Selected: selected == ""})
	for _, m := range models {
		label := agentModelLabel(page, m, agentsapp.ModelFamily(m))
		opts = append(opts, historySelectOption{Value: m, Label: label, Selected: selected == m})
	}
	return opts
}

func historySourceOptions(page web.Page, sources []string, selected string) []historySelectOption {
	opts := make([]historySelectOption, 0, len(sources)+1)
	opts = append(opts, historySelectOption{Value: "", Label: page.T("history.filter.all_sources"), Selected: selected == ""})
	for _, src := range sources {
		opts = append(opts, historySelectOption{Value: src, Label: sourceLabel(page, src), Selected: selected == src})
	}
	return opts
}

func historyProjectOptions(page web.Page, projects []string, selected string) []historySelectOption {
	opts := make([]historySelectOption, 0, len(projects)+1)
	opts = append(opts, historySelectOption{Value: "", Label: page.T("history.filter.all_projects"), Selected: selected == ""})
	for _, proj := range projects {
		opts = append(opts, historySelectOption{Value: proj, Label: proj, Selected: selected == proj})
	}
	return opts
}

func historyGroupViews(page web.Page, groups []application.HistoryGroup, f application.HistoryFilter, selectedID string) []historyGroupView {
	out := make([]historyGroupView, 0, len(groups))
	for _, g := range groups {
		out = append(out, historyGroupViewOf(page, g, f, selectedID))
	}
	return out
}

func historyGroupViewOf(page web.Page, g application.HistoryGroup, f application.HistoryFilter, selectedID string) historyGroupView {
	isGroup := g.AgentCount > 1
	statusLabel, statusClass := historyStatusDisplay(page, g.Status)
	cost, costTitle := historyCostDisplay(page, g.Tokens.Total, g.Cost, g.Unpriced)
	agentModel := joinNonEmpty(dotSeparator, typeLabel(page, g.PrimaryType), agentModelLabel(page, g.PrimaryModel, g.PrimaryFam))
	countLabel := ""
	if isGroup {
		countLabel = page.Count(g.AgentCount, keyCountAgentOne, keyCountAgentOther)
		agentModel = joinNonEmpty(dotSeparator, countLabel, groupModelsLabel(page, g.Models, g.PrimaryModel, g.PrimaryFam))
	}
	var children []historyAgentView
	if isGroup {
		children = make([]historyAgentView, 0, len(g.Agents))
		for _, a := range g.Agents {
			children = append(children, historyAgentViewOf(page, g.ID, a, f, selectedID))
		}
	}
	return historyGroupView{
		ID:              g.ID,
		IsGroup:         isGroup,
		Open:            g.AutoOpen,
		Selected:        g.ID == selectedID,
		ToggleHref:      historyHref(f, f.Selected, f.Limit, toggleOpenID(f.Open, g.ID)),
		SelectHref:      historyHref(f, g.ID, f.Limit, f.Open),
		Task:            g.Task,
		Subline:         historySubline(page, g.Project, g.Branch, g.Ticket, g.Task, g.FirstSeen, g.LastActivity),
		Ticket:          g.Ticket,
		AgentCountLabel: countLabel,
		AgentModel:      agentModel,
		ModelTitle:      strings.Join(g.Models, ", "),
		Source:          historySourceLabels(page, g.Sources),
		Status:          statusLabel,
		StatusClass:     statusClass,
		Duration:        page.Dur(g.Duration),
		Tokens:          page.Compact(g.Tokens.Total),
		TokensTitle:     page.Num(g.Tokens.Total),
		Cost:            cost,
		Unpriced:        g.Unpriced,
		CostTitle:       costTitle,
		Agents:          children,
	}
}

func historyAgentViewOf(page web.Page, groupID string, a application.HistoryAgent, f application.HistoryFilter, selectedID string) historyAgentView {
	statusLabel, statusClass := historyStatusDisplay(page, a.Status)
	cost, costTitle := historyCostDisplay(page, a.Tokens.Total, a.Cost, a.Unpriced)
	return historyAgentView{
		ID:            a.ID,
		ParentGroupID: groupID,
		SelectHref:    historyHref(f, a.ID, f.Limit, f.Open),
		ChatHref:      chatAgentHref(a.ID),
		Selected:      a.ID == selectedID,
		Matched:       a.Matched,
		IsLead:        a.IsLead,
		Task:          a.Task,
		Project:       historyAgentSubline(page, a.Project, a.Task, a.FirstSeen, a.LastActivity),
		AgentModel:    joinNonEmpty(dotSeparator, typeLabel(page, a.Type), agentModelLabel(page, a.Model, a.Family)),
		ModelTitle:    a.Model,
		Source:        sourceLabel(page, a.Source),
		Status:        statusLabel,
		StatusClass:   statusClass,
		Duration:      page.Dur(a.Duration),
		Tokens:        page.Compact(a.Tokens.Total),
		TokensTitle:   page.Num(a.Tokens.Total),
		Cost:          cost,
		Unpriced:      a.Unpriced,
		CostTitle:     costTitle,
	}
}

func historyInspectorOf(page web.Page, sel *application.HistorySelection, f application.HistoryFilter) *historyInspectorView {
	if sel == nil {
		return nil
	}
	closeHref := historyHref(f, application.HistorySelectedNone, f.Limit, f.Open)
	if sel.IsGroup {
		return groupInspectorView(page, sel.Group, sel.Explicit, closeHref, f)
	}
	return agentInspectorView(page, sel.Agent, sel.Explicit, closeHref)
}

func agentInspectorView(page web.Page, a application.HistoryAgent, explicit bool, closeHref string) *historyInspectorView {
	statusLabel, statusClass := historyStatusDisplay(page, a.Status)
	cost, costTitle := historyCostDisplay(page, a.Tokens.Total, a.Cost, a.Unpriced)
	lastAct := ""
	if !a.LastActivity.IsZero() {
		lastAct = page.DateTime(a.LastActivity)
	}
	pricedNote := ""
	if a.Unpriced && a.Cost > 0 {
		pricedNote = page.T("history.cost.priced_part", page.Money(a.Cost))
	}
	return &historyInspectorView{
		IsGroup:           false,
		Explicit:          explicit,
		CloseHref:         closeHref,
		Heading:           page.T("history.inspector.title"),
		Task:              a.Task,
		Project:           a.Project,
		Status:            statusLabel,
		StatusClass:       statusClass,
		Agent:             typeLabel(page, a.Type),
		Model:             agentModelLabel(page, a.Model, a.Family),
		ModelTitle:        a.Model,
		Source:            sourceLabel(page, a.Source),
		Branch:            a.Branch,
		Ticket:            a.Ticket,
		LastActivity:      lastAct,
		Duration:          page.Dur(a.Duration),
		TokensTotal:       page.Compact(a.Tokens.Total),
		TokensTotalTitle:  page.Num(a.Tokens.Total),
		TokensInput:       page.Compact(a.Tokens.Input),
		TokensInputTitle:  page.Num(a.Tokens.Input),
		TokensOutput:      page.Compact(a.Tokens.Output),
		TokensOutputTitle: page.Num(a.Tokens.Output),
		TokensCache:       page.Compact(a.Tokens.Cache()),
		TokensCacheTitle:  page.Num(a.Tokens.Cache()),
		Cost:              cost,
		Unpriced:          a.Unpriced,
		CostTitle:         costTitle,
		PricedPartNote:    pricedNote,
		ChatHref:          chatAgentHref(a.ID),
		SessionID:         a.ID,
	}
}

func groupInspectorView(page web.Page, g application.HistoryGroup, explicit bool, closeHref string, f application.HistoryFilter) *historyInspectorView {
	statusLabel, statusClass := historyStatusDisplay(page, g.Status)
	cost, costTitle := historyCostDisplay(page, g.Tokens.Total, g.Cost, g.Unpriced)
	lastAct := ""
	if !g.LastActivity.IsZero() {
		lastAct = page.DateTime(g.LastActivity)
	}
	pricedNote := ""
	if g.Unpriced && g.Cost > 0 {
		pricedNote = page.T("history.cost.priced_part", page.Money(g.Cost))
	}
	agents := make([]historyInspectorAgentView, 0, len(g.Agents))
	for _, a := range g.Agents {
		aStatus, aClass := historyStatusDisplay(page, a.Status)
		aCost, _ := historyCostDisplay(page, a.Tokens.Total, a.Cost, a.Unpriced)
		agents = append(agents, historyInspectorAgentView{
			ID:          a.ID,
			SelectHref:  historyHref(f, a.ID, f.Limit, f.Open),
			ChatHref:    chatAgentHref(a.ID),
			Type:        typeLabel(page, a.Type),
			Model:       agentModelLabel(page, a.Model, a.Family),
			Status:      aStatus,
			StatusClass: aClass,
			Tokens:      page.Compact(a.Tokens.Total),
			Cost:        aCost,
			Unpriced:    a.Unpriced,
		})
	}
	return &historyInspectorView{
		IsGroup:           true,
		Explicit:          explicit,
		CloseHref:         closeHref,
		Heading:           page.T("history.inspector.group_title"),
		Task:              g.Task,
		Project:           g.Project,
		Status:            statusLabel,
		StatusClass:       statusClass,
		Agent:             page.Count(g.AgentCount, keyCountAgentOne, keyCountAgentOther),
		Model:             groupModelsLabel(page, g.Models, g.PrimaryModel, g.PrimaryFam),
		ModelTitle:        strings.Join(g.Models, ", "),
		Source:            historySourceLabels(page, g.Sources),
		Branch:            g.Branch,
		Ticket:            g.Ticket,
		LastActivity:      lastAct,
		Duration:          page.Dur(g.Duration),
		TokensTotal:       page.Compact(g.Tokens.Total),
		TokensTotalTitle:  page.Num(g.Tokens.Total),
		TokensInput:       page.Compact(g.Tokens.Input),
		TokensInputTitle:  page.Num(g.Tokens.Input),
		TokensOutput:      page.Compact(g.Tokens.Output),
		TokensOutputTitle: page.Num(g.Tokens.Output),
		TokensCache:       page.Compact(g.Tokens.Cache()),
		TokensCacheTitle:  page.Num(g.Tokens.Cache()),
		Cost:              cost,
		Unpriced:          g.Unpriced,
		CostTitle:         costTitle,
		PricedPartNote:    pricedNote,
		ChatHref:          chatAgentHref(g.LeadID),
		SessionID:         g.LeadID,
		Agents:            agents,
	}
}

func historyStatusDisplay(page web.Page, status string) (string, string) {
	if status == agentsapp.StatusRunning {
		return page.T(keyStatusRunning), "hist-status is-running"
	}
	return page.T(keyStatusFinished), "hist-status is-finished"
}

func historyCostDisplay(page web.Page, tokens int64, cost float64, unpriced bool) (string, string) {
	if unpriced {
		if cost > 0 {
			return page.T("history.cost.unpriced"), page.T("history.cost.priced_part", page.Money(cost))
		}
		return page.T("history.cost.unpriced"), page.T("history.cost.unpriced_note")
	}
	return costLabel(page, tokens, cost), ""
}

func groupModelsLabel(page web.Page, models []string, primaryModel, primaryFam string) string {
	if len(models) == 0 {
		return agentModelLabel(page, primaryModel, primaryFam)
	}
	labels := make([]string, 0, len(models))
	for _, m := range models {
		label := agentModelLabel(page, m, agentsapp.ModelFamily(m))
		if label != "" {
			labels = append(labels, label)
		}
	}
	if len(labels) <= 2 {
		return strings.Join(labels, ", ")
	}
	return labels[0] + ", +" + page.Num(int64(len(labels)-1))
}

func historySubline(page web.Page, project, branch, ticket, task string, firstSeen, lastActivity time.Time) string {
	parts := make([]string, 0, 2)
	if project != "" {
		parts = append(parts, project)
	}
	if branch != "" && !strings.EqualFold(branch, task) && !strings.EqualFold(branch, project) {
		parts = append(parts, branch)
	} else if ticket != "" && !strings.Contains(strings.ToUpper(task), ticket) {
		parts = append(parts, ticket)
	}
	sub := strings.Join(parts, dotSeparator)
	if sub == "" || strings.EqualFold(strings.TrimSpace(sub), strings.TrimSpace(task)) {
		return historyStartedLabel(page, firstSeen, lastActivity)
	}
	return sub
}

func historyAgentSubline(page web.Page, project, task string, firstSeen, lastActivity time.Time) string {
	if project == "" || strings.EqualFold(strings.TrimSpace(project), strings.TrimSpace(task)) {
		return historyStartedLabel(page, firstSeen, lastActivity)
	}
	return project
}

func historyStartedLabel(page web.Page, firstSeen, lastActivity time.Time) string {
	started := firstSeen
	if started.IsZero() {
		started = lastActivity
	}
	if started.IsZero() {
		return ""
	}
	return page.T("history.started", page.DateTime(started))
}

func chatAgentHref(id string) string {
	if id == "" {
		return "/chat"
	}
	return "/chat?agent=" + url.QueryEscape(id)
}

func historySourceLabels(page web.Page, sources []string) string {
	labels := make([]string, 0, len(sources))
	for _, source := range sources {
		labels = append(labels, sourceLabel(page, source))
	}
	return strings.Join(labels, " + ")
}

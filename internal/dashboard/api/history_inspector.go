package api

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	inspectorAgentsVisibleLimit = 12
	folderMiddleEllipsisLimit   = 28
	shortSessionIDRunes         = 12
	tinyCostThreshold           = 0.01
	descLongRuneThreshold       = 260
	descLongNewlineThreshold    = 6
)

type historyModelShareView struct {
	Name        string
	RawName     string
	FamilyClass string
	Tokens      string
	TokensTitle string
	Percent     int
	PctClass    string
	Cost        string
	Unpriced    bool
	CostTitle   string
}

type historyInspectorAgentView struct {
	ID            string
	SelectHref    string
	ChatHref      string
	OpenChatLabel string
	Role          string
	FamilyClass   string
	Model         string
	ModelTitle    string
	Status        string
	StatusClass   string
	IsRunning     bool
	RowTitle      string
	Tokens        string
	TokensTitle   string
	Cost          string
	Unpriced      bool
	Duration      string
	IsLead        bool
}

type historyInspectorView struct {
	IsGroup           bool
	Explicit          bool
	Key               string
	CloseHref         string
	Heading           string
	Eyebrow           string
	EyebrowTitle      string
	Task              string
	Project           string
	Status            string
	StatusClass       string
	Source            string
	Branch            string
	Ticket            string
	Folder            string
	FolderTitle       string
	LastActivityRel   string
	LastActivityExact string
	Started           string
	SummaryTokens     string
	SummaryTokensFull string
	SummaryCost       string
	SummaryUnpriced   bool
	SummaryCostTitle  string
	SummaryAgents     string
	SummaryDuration   string
	SummaryDurTitle   string
	TokensInput       string
	TokensInputTitle  string
	TokensOutput      string
	TokensOutputTitle string
	TokensCache       string
	TokensCacheTitle  string
	PricedPartNote    string
	ModelShares       []historyModelShareView
	Agents            []historyInspectorAgentView
	ExtraAgents       []historyInspectorAgentView
	ExtraAgentsLabel  string
	Description       string
	DescriptionLong   bool
	ChatHref          string
	SessionID         string
}

type inspectorInput struct {
	isGroup         bool
	explicit        bool
	key             string
	closeHref       string
	heading         string
	ticket          string
	sessionID       string
	task            string
	description     string
	project         string
	status          string
	source          string
	branch          string
	cwd             string
	firstSeen       time.Time
	lastActivity    time.Time
	workingDuration time.Duration
	tokens          application.HistoryTokens
	cost            float64
	unpriced        bool
	agentCount      int
	shares          []application.HistoryModelShare
	agents          []application.HistoryAgent
}

func historyInspectorOf(page web.Page, sel *application.HistorySelection, f application.HistoryFilter, homeDir string, now time.Time) *historyInspectorView {
	if sel == nil {
		return nil
	}
	closeHref := historyHref(f, application.HistorySelectedNone, f.Limit, f.Open)
	if sel.IsGroup {
		return buildInspectorView(page, groupInspectorInput(page, sel.Group, sel.Explicit, closeHref), f, homeDir, now)
	}
	return buildInspectorView(page, agentInspectorInput(page, sel.Agent, sel.Explicit, closeHref), f, homeDir, now)
}

func agentInspectorInput(page web.Page, a application.HistoryAgent, explicit bool, closeHref string) inspectorInput {
	return inspectorInput{
		isGroup:         false,
		explicit:        explicit,
		key:             a.ID,
		closeHref:       closeHref,
		heading:         page.T("history.inspector.title"),
		ticket:          a.Ticket,
		sessionID:       a.ID,
		task:            a.Task,
		description:     a.Description,
		project:         a.Project,
		status:          a.Status,
		source:          sourceLabel(page, a.Source),
		branch:          a.Branch,
		cwd:             a.Cwd,
		firstSeen:       a.FirstSeen,
		lastActivity:    a.LastActivity,
		workingDuration: a.Duration,
		tokens:          a.Tokens,
		cost:            a.Cost,
		unpriced:        a.Unpriced,
		agentCount:      1,
		shares:          a.ModelBreakdown,
		agents:          []application.HistoryAgent{a},
	}
}

func groupInspectorInput(page web.Page, g application.HistoryGroup, explicit bool, closeHref string) inspectorInput {
	workingDur := g.WorkingDuration
	if workingDur == 0 {
		workingDur = g.Duration
	}
	return inspectorInput{
		isGroup:         true,
		explicit:        explicit,
		key:             g.ID,
		closeHref:       closeHref,
		heading:         page.T("history.inspector.group_title"),
		ticket:          g.Ticket,
		sessionID:       g.LeadID,
		task:            g.Task,
		description:     g.Description,
		project:         g.Project,
		status:          g.Status,
		source:          historySourceLabels(page, g.Sources),
		branch:          g.Branch,
		cwd:             g.Cwd,
		firstSeen:       g.FirstSeen,
		lastActivity:    g.LastActivity,
		workingDuration: workingDur,
		tokens:          g.Tokens,
		cost:            g.Cost,
		unpriced:        g.Unpriced,
		agentCount:      g.AgentCount,
		shares:          g.ModelBreakdown,
		agents:          g.Agents,
	}
}

func buildInspectorView(page web.Page, in inspectorInput, f application.HistoryFilter, homeDir string, now time.Time) *historyInspectorView {
	statusLabel, statusClass := historyStatusDisplay(page, in.status)
	eyebrow, eyebrowTitle, title := inspectorHeadText(in.ticket, in.sessionID, in.task, in.description)
	relAct, exactAct := relativeAndExactTime(page, in.lastActivity, now)
	desc := strings.TrimSpace(firstNonEmpty(in.description, in.task))
	visible, extra := splitInspectorAgents(page, in.agents, f)
	extraLabel := ""
	if len(extra) > 0 {
		extraLabel = page.T("history.inspector.show_more_agents", len(extra))
	}
	view := &historyInspectorView{
		IsGroup:           in.isGroup,
		Explicit:          in.explicit,
		Key:               in.key,
		CloseHref:         in.closeHref,
		Heading:           in.heading,
		Eyebrow:           eyebrow,
		EyebrowTitle:      eyebrowTitle,
		Task:              title,
		Project:           in.project,
		Status:            statusLabel,
		StatusClass:       statusClass,
		Source:            in.source,
		Branch:            in.branch,
		Ticket:            in.ticket,
		Folder:            formatFolderPath(in.cwd, homeDir),
		FolderTitle:       in.cwd,
		LastActivityRel:   relAct,
		LastActivityExact: exactAct,
		Started:           exactDateTime(page, in.firstSeen),
		Agents:            visible,
		ExtraAgents:       extra,
		ExtraAgentsLabel:  extraLabel,
		Description:       desc,
		DescriptionLong:   isLongDescription(desc),
		ChatHref:          chatAgentHref(in.sessionID),
		SessionID:         in.sessionID,
	}
	applyInspectorMetrics(page, view, in)
	return view
}

func applyInspectorMetrics(page web.Page, view *historyInspectorView, in inspectorInput) {
	sumCost, costTitle := inspectorSummaryCost(page, in.tokens.Total, in.cost, in.unpriced)
	view.SummaryTokens = page.T("history.inspector.tokens_word", page.Compact(in.tokens.Total))
	view.SummaryTokensFull = page.Num(in.tokens.Total)
	view.SummaryCost = sumCost
	view.SummaryUnpriced = in.unpriced
	view.SummaryCostTitle = costTitle
	view.SummaryAgents = page.Count(in.agentCount, keyCountAgentOne, keyCountAgentOther)
	view.SummaryDuration = page.Dur(in.workingDuration)
	view.SummaryDurTitle = page.T("history.inspector.working_time_note")
	view.TokensInput = page.Compact(in.tokens.Input)
	view.TokensInputTitle = page.Num(in.tokens.Input)
	view.TokensOutput = page.Compact(in.tokens.Output)
	view.TokensOutputTitle = page.Num(in.tokens.Output)
	view.TokensCache = page.Compact(in.tokens.Cache())
	view.TokensCacheTitle = page.Num(in.tokens.Cache())
	view.PricedPartNote = pricedPartNote(page, in.cost, in.unpriced)
	view.ModelShares = modelShareViews(page, in.shares)
}

func inspectorHeadText(ticket, id, task, description string) (string, string, string) {
	eyebrow, eyebrowTitle := inspectorEyebrow(ticket, id)
	title := strings.TrimSpace(task)
	if ticket != "" && strings.EqualFold(title, ticket) {
		firstLine, _, _ := strings.Cut(strings.TrimSpace(description), "\n")
		stripped := strings.TrimSpace(domain.StripTicketPrefix(firstLine, ticket))
		if stripped != "" && !strings.EqualFold(stripped, ticket) {
			title = stripped
		}
	}
	if strings.EqualFold(title, eyebrow) {
		eyebrow, eyebrowTitle = "", ""
	}
	return eyebrow, eyebrowTitle, title
}

func splitInspectorAgents(page web.Page, agents []application.HistoryAgent, f application.HistoryFilter) ([]historyInspectorAgentView, []historyInspectorAgentView) {
	all := make([]historyInspectorAgentView, 0, len(agents))
	for _, a := range agents {
		all = append(all, inspectorAgentRow(page, a, f))
	}
	if len(all) <= inspectorAgentsVisibleLimit {
		return all, nil
	}
	return all[:inspectorAgentsVisibleLimit], all[inspectorAgentsVisibleLimit:]
}

func inspectorAgentRow(page web.Page, a application.HistoryAgent, f application.HistoryFilter) historyInspectorAgentView {
	aStatus, aClass := historyStatusDisplay(page, a.Status)
	role := typeLabel(page, a.Type)
	if a.IsLead {
		role = typeLabel(page, "lead")
	}
	modelLabel, modelTitle, fam := inspectorAgentModel(page, a)
	return historyInspectorAgentView{
		ID:            a.ID,
		SelectHref:    historyHref(f, a.ID, f.Limit, f.Open),
		ChatHref:      chatAgentHref(a.ID),
		OpenChatLabel: page.T("history.inspector.open_chat"),
		Role:          role,
		FamilyClass:   familyClass(fam),
		Model:         modelLabel,
		ModelTitle:    modelTitle,
		Status:        aStatus,
		StatusClass:   aClass,
		IsRunning:     a.Status == agentsapp.StatusRunning,
		RowTitle:      joinNonEmpty(dotSeparator, role, modelTitle, aStatus),
		Tokens:        page.Compact(a.Tokens.Total),
		TokensTitle:   page.Num(a.Tokens.Total),
		Cost:          approxCost(page, a.Tokens.Total, a.Cost, a.Unpriced, "history.cost.na"),
		Unpriced:      a.Unpriced,
		Duration:      page.Dur(a.Duration),
		IsLead:        a.IsLead,
	}
}

func inspectorAgentModel(page web.Page, a application.HistoryAgent) (string, string, string) {
	if len(a.ModelBreakdown) <= 1 {
		label := agentModelLabel(page, a.Model, a.Family)
		return label, firstNonEmpty(a.Model, label), a.Family
	}
	primary := a.ModelBreakdown[0]
	mainLabel := agentModelLabel(page, primary.Model, primary.Family)
	names := make([]string, 0, len(a.ModelBreakdown))
	for _, s := range a.ModelBreakdown {
		names = append(names, agentModelLabel(page, s.Model, s.Family))
	}
	display := fmt.Sprintf("%s +%d", mainLabel, len(a.ModelBreakdown)-1)
	return display, strings.Join(names, ", "), firstNonEmpty(primary.Family, a.Family)
}

func modelShareViews(page web.Page, shares []application.HistoryModelShare) []historyModelShareView {
	out := make([]historyModelShareView, 0, len(shares))
	for _, s := range shares {
		cost := approxCost(page, s.Tokens, s.Cost, s.Unpriced, "history.cost.unpriced")
		costTitle := ""
		if s.Unpriced {
			costTitle = page.T("history.cost.unpriced_note")
		}
		out = append(out, historyModelShareView{
			Name:        agentModelLabel(page, s.Model, s.Family),
			RawName:     s.Model,
			FamilyClass: familyClass(firstNonEmpty(s.Family, agentsapp.ModelFamily(s.Model))),
			Tokens:      page.Compact(s.Tokens),
			TokensTitle: page.Num(s.Tokens),
			Percent:     s.Percent,
			PctClass:    pctClass(s.Percent),
			Cost:        cost,
			Unpriced:    s.Unpriced,
			CostTitle:   costTitle,
		})
	}
	return out
}

func inspectorSummaryCost(page web.Page, tokens int64, cost float64, unpriced bool) (string, string) {
	if unpriced {
		if cost > 0 {
			return page.T("history.cost.unpriced"), page.T("history.cost.priced_part", page.Money(cost))
		}
		return page.T("history.cost.unpriced"), page.T("history.cost.unpriced_note")
	}
	return approxCost(page, tokens, cost, false, "history.cost.unpriced"), ""
}

func approxCost(page web.Page, tokens int64, cost float64, unpriced bool, unknownKey string) string {
	if unpriced || (tokens == 0 && cost == 0) || (tokens > 0 && cost == 0) {
		return page.T(unknownKey)
	}
	if cost > 0 && cost < tinyCostThreshold {
		return "≈<$0.01"
	}
	return "≈" + page.Money(cost)
}

func pricedPartNote(page web.Page, cost float64, unpriced bool) string {
	if unpriced && cost > 0 {
		return page.T("history.cost.priced_part", page.Money(cost))
	}
	return ""
}

func inspectorEyebrow(ticket, id string) (string, string) {
	if strings.TrimSpace(ticket) != "" {
		return ticket, ticket
	}
	trimmed := strings.TrimSpace(id)
	runes := []rune(trimmed)
	if len(runes) <= shortSessionIDRunes {
		return trimmed, trimmed
	}
	return string(runes[:shortSessionIDRunes]) + "…", trimmed
}

func formatFolderPath(cwd, homeDir string) string {
	p := strings.TrimSpace(cwd)
	if p == "" {
		return ""
	}
	if homeDir != "" {
		home := strings.TrimRight(homeDir, "/")
		if p == home {
			p = "~"
		} else if strings.HasPrefix(p, home+"/") {
			p = "~" + p[len(home):]
		}
	}
	return middleEllipsis(p, folderMiddleEllipsisLimit)
}

func middleEllipsis(text string, limit int) string {
	runes := []rune(text)
	if limit < 5 || len(runes) <= limit {
		return text
	}
	head := (limit - 1) / 2
	tail := limit - 1 - head
	return string(runes[:head]) + "…" + string(runes[len(runes)-tail:])
}

func relativeAndExactTime(page web.Page, at, now time.Time) (string, string) {
	if at.IsZero() {
		return "", ""
	}
	exact := page.DateTime(at)
	diff := now.Sub(at)
	if diff < time.Minute {
		return page.T("history.rel.just_now"), exact
	}
	if diff < time.Hour {
		return page.T("history.rel.minutes", int(diff/time.Minute)), exact
	}
	if diff < 24*time.Hour {
		return page.T("history.rel.hours", int(diff/time.Hour)), exact
	}
	return page.T("history.rel.days", int(diff/(24*time.Hour))), exact
}

func exactDateTime(page web.Page, at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return page.DateTime(at)
}

func isLongDescription(desc string) bool {
	return utf8.RuneCountInString(desc) > descLongRuneThreshold || strings.Count(desc, "\n") >= descLongNewlineThreshold
}

func (s historyModelShareView) AriaLabel() string {
	return fmt.Sprintf("%s %s (%d%%)", s.Name, s.Tokens, s.Percent)
}

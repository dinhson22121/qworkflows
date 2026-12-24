package api

import (
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	inspectorAgentsVisibleLimit = 12
	folderMiddleEllipsisLimit   = 40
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
	ID          string
	SelectHref  string
	ChatHref    string
	Role        string
	FamilyClass string
	Model       string
	ModelTitle  string
	Status      string
	StatusClass string
	Tokens      string
	TokensTitle string
	Cost        string
	Unpriced    bool
	Duration    string
	IsLead      bool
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

func historyInspectorOf(page web.Page, sel *application.HistorySelection, f application.HistoryFilter, now time.Time) *historyInspectorView {
	if sel == nil {
		return nil
	}
	closeHref := historyHref(f, application.HistorySelectedNone, f.Limit, f.Open)
	homeDir, _ := os.UserHomeDir()
	if sel.IsGroup {
		return groupInspectorView(page, sel.Group, sel.Explicit, closeHref, f, homeDir, now)
	}
	return agentInspectorView(page, sel.Agent, sel.Explicit, closeHref, f, homeDir, now)
}

func agentInspectorView(
	page web.Page,
	a application.HistoryAgent,
	explicit bool,
	closeHref string,
	f application.HistoryFilter,
	homeDir string,
	now time.Time,
) *historyInspectorView {
	statusLabel, statusClass := historyStatusDisplay(page, a.Status)
	sumCost, costTitle := inspectorSummaryCost(page, a.Tokens.Total, a.Cost, a.Unpriced)
	eyebrow, eyebrowTitle := inspectorEyebrow(a.Ticket, a.ID)
	folderDisp := formatFolderPath(a.Cwd, homeDir)
	relAct, exactAct := relativeAndExactTime(page, a.LastActivity, now)
	started := exactDateTime(page, a.FirstSeen)
	desc := strings.TrimSpace(firstNonEmpty(a.Description, a.Task))
	agents := []historyInspectorAgentView{inspectorAgentRow(page, a, f)}
	return &historyInspectorView{
		IsGroup:           false,
		Explicit:          explicit,
		Key:               a.ID,
		CloseHref:         closeHref,
		Heading:           page.T("history.inspector.title"),
		Eyebrow:           eyebrow,
		EyebrowTitle:      eyebrowTitle,
		Task:              a.Task,
		Project:           a.Project,
		Status:            statusLabel,
		StatusClass:       statusClass,
		Source:            sourceLabel(page, a.Source),
		Branch:            a.Branch,
		Ticket:            a.Ticket,
		Folder:            folderDisp,
		FolderTitle:       a.Cwd,
		LastActivityRel:   relAct,
		LastActivityExact: exactAct,
		Started:           started,
		SummaryTokens:     page.T("history.inspector.tokens_word", page.Compact(a.Tokens.Total)),
		SummaryTokensFull: page.Num(a.Tokens.Total),
		SummaryCost:       sumCost,
		SummaryUnpriced:   a.Unpriced,
		SummaryCostTitle:  costTitle,
		SummaryAgents:     page.Count(1, keyCountAgentOne, keyCountAgentOther),
		SummaryDuration:   page.Dur(a.Duration),
		SummaryDurTitle:   page.T("history.inspector.working_time_note"),
		TokensInput:       page.Compact(a.Tokens.Input),
		TokensInputTitle:  page.Num(a.Tokens.Input),
		TokensOutput:      page.Compact(a.Tokens.Output),
		TokensOutputTitle: page.Num(a.Tokens.Output),
		TokensCache:       page.Compact(a.Tokens.Cache()),
		TokensCacheTitle:  page.Num(a.Tokens.Cache()),
		PricedPartNote:    pricedPartNote(page, a.Cost, a.Unpriced),
		ModelShares:       modelShareViews(page, a.ModelBreakdown),
		Agents:            agents,
		Description:       desc,
		DescriptionLong:   isLongDescription(desc),
		ChatHref:          chatAgentHref(a.ID),
		SessionID:         a.ID,
	}
}

func groupInspectorView(
	page web.Page,
	g application.HistoryGroup,
	explicit bool,
	closeHref string,
	f application.HistoryFilter,
	homeDir string,
	now time.Time,
) *historyInspectorView {
	statusLabel, statusClass := historyStatusDisplay(page, g.Status)
	sumCost, costTitle := inspectorSummaryCost(page, g.Tokens.Total, g.Cost, g.Unpriced)
	eyebrow, eyebrowTitle := inspectorEyebrow(g.Ticket, g.LeadID)
	folderDisp := formatFolderPath(g.Cwd, homeDir)
	relAct, exactAct := relativeAndExactTime(page, g.LastActivity, now)
	started := exactDateTime(page, g.FirstSeen)
	desc := strings.TrimSpace(firstNonEmpty(g.Description, g.Task))
	visible, extra := splitInspectorAgents(page, g.Agents, f)
	extraLabel := ""
	if len(extra) > 0 {
		extraLabel = page.T("history.inspector.show_more_agents", len(extra))
	}
	workingDur := g.WorkingDuration
	if workingDur == 0 {
		workingDur = g.Duration
	}
	return &historyInspectorView{
		IsGroup:           true,
		Explicit:          explicit,
		Key:               g.ID,
		CloseHref:         closeHref,
		Heading:           page.T("history.inspector.group_title"),
		Eyebrow:           eyebrow,
		EyebrowTitle:      eyebrowTitle,
		Task:              g.Task,
		Project:           g.Project,
		Status:            statusLabel,
		StatusClass:       statusClass,
		Source:            historySourceLabels(page, g.Sources),
		Branch:            g.Branch,
		Ticket:            g.Ticket,
		Folder:            folderDisp,
		FolderTitle:       g.Cwd,
		LastActivityRel:   relAct,
		LastActivityExact: exactAct,
		Started:           started,
		SummaryTokens:     page.T("history.inspector.tokens_word", page.Compact(g.Tokens.Total)),
		SummaryTokensFull: page.Num(g.Tokens.Total),
		SummaryCost:       sumCost,
		SummaryUnpriced:   g.Unpriced,
		SummaryCostTitle:  costTitle,
		SummaryAgents:     page.Count(g.AgentCount, keyCountAgentOne, keyCountAgentOther),
		SummaryDuration:   page.Dur(workingDur),
		SummaryDurTitle:   page.T("history.inspector.working_time_note"),
		TokensInput:       page.Compact(g.Tokens.Input),
		TokensInputTitle:  page.Num(g.Tokens.Input),
		TokensOutput:      page.Compact(g.Tokens.Output),
		TokensOutputTitle: page.Num(g.Tokens.Output),
		TokensCache:       page.Compact(g.Tokens.Cache()),
		TokensCacheTitle:  page.Num(g.Tokens.Cache()),
		PricedPartNote:    pricedPartNote(page, g.Cost, g.Unpriced),
		ModelShares:       modelShareViews(page, g.ModelBreakdown),
		Agents:            visible,
		ExtraAgents:       extra,
		ExtraAgentsLabel:  extraLabel,
		Description:       desc,
		DescriptionLong:   isLongDescription(desc),
		ChatHref:          chatAgentHref(g.LeadID),
		SessionID:         g.LeadID,
	}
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
	return historyInspectorAgentView{
		ID:          a.ID,
		SelectHref:  historyHref(f, a.ID, f.Limit, f.Open),
		ChatHref:    chatAgentHref(a.ID),
		Role:        role,
		FamilyClass: familyClass(a.Family),
		Model:       agentModelLabel(page, a.Model, a.Family),
		ModelTitle:  a.Model,
		Status:      aStatus,
		StatusClass: aClass,
		Tokens:      page.Compact(a.Tokens.Total),
		TokensTitle: page.Num(a.Tokens.Total),
		Cost:        approxCost(page, a.Tokens.Total, a.Cost, a.Unpriced, "history.cost.na"),
		Unpriced:    a.Unpriced,
		Duration:    page.Dur(a.Duration),
		IsLead:      a.IsLead,
	}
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

package api

import (
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	chatPath        = "/chat"
	maxBubbleTicket = 3
)

type overviewView struct {
	web.Page
	Ranges       []usageRangeOption
	SpendLabel   string
	Spend        string
	Tokens       string
	TokensTitle  string
	WorkingTitle string
	Cards        []agentCardView
	More         string
	Report       reportView
	Insight      insightView
	Companion    companionView
	Sources      []sourceStatusView
	LastSync     string
}

type agentCardView struct {
	Key        string
	Href       string
	Title      string
	Family     string
	State      string
	StateClass string
	Usage      string
	Task       string
	When       string
	Since      string
	Age        string
	Tool       string
}

type sourceStatusView struct {
	Name       string
	Title      string
	Available  bool
	StateLabel string
}

func rangeParam(days int) string {
	for param, value := range overviewRanges {
		if value == days {
			return param
		}
	}
	return rangeToday
}

func rangeName(page web.Page, days int) string {
	if days == overviewRanges[rangeToday] {
		return page.T("overview.v4.range.today")
	}
	return page.T("overview.v4.range.days", days)
}

func newOverviewView(page web.Page, ov application.Overview, waitingLeads []WaitingLead, now time.Time) overviewView {
	chat := chatResultFromWaitingLeads(waitingLeads)
	waiting, waitingHref := waitingSummary(ov.Waiting, waitingLeads)
	sources, lastSync := sourceStatusViews(page, ov.Sources, now)
	view := overviewView{
		Page:         page,
		SpendLabel:   page.T("overview.v4.spend", rangeName(page, ov.Days)),
		Spend:        usageCostOf(page, ov.Total).text(page),
		Tokens:       page.Compact(ov.Total.Tokens),
		TokensTitle:  page.Num(ov.Total.Tokens),
		WorkingTitle: page.T("overview.v4.working", ov.WorkingCount),
		Report:       newReportView(page, ov),
		Insight:      newInsightView(page, ov, waiting, waitingHref),
		Companion:    overviewCompanion(page, ov, chat, waiting),
		Sources:      sources,
		LastSync:     lastSync,
	}
	for _, days := range ov.Ranges {
		view.Ranges = append(view.Ranges, usageRangeOption{
			Label:  page.T("overview.v4.range.short." + rangeParam(days)),
			Href:   "/?" + queryRange + "=" + rangeParam(days),
			Active: days == ov.Days,
		})
	}
	for _, card := range ov.Working {
		view.Cards = append(view.Cards, agentCardViewOf(page, card, chat, now))
	}
	if ov.More > 0 {
		view.More = page.T("overview.v4.more_agents", ov.More)
	}
	return view
}

func agentCardViewOf(page web.Page, card application.AgentCard, chat ChatPanelResult, now time.Time) agentCardView {
	cost := usageCostOf(page, card.UsageTally).text(page)
	view := agentCardView{
		Key:    "agent-" + card.ID,
		Href:   workspaceHref(card.ID, chat.LeadByCLISession),
		Title:  typeLabel(page, card.Type) + dotSeparator + agentModelLabel(page, card.Model, card.Family),
		Family: familyClass(card.Family),
		Usage:  page.T("overview.agent.tokens", page.Compact(card.Tokens)) + dotSeparator + cost,
		Task:   firstNonEmpty(card.Task, card.Project),
	}
	view.State, view.StateClass = cardState(page, card, chat.WaitingCLI[card.ID])
	if view.StateClass == "is-working" || view.StateClass == "is-waiting" {
		view.When = page.T("overview.v4.active")
		view.Since = sinceMillis(card.FirstSeen)
		view.Age = page.Dur(now.Sub(card.FirstSeen))
		view.Tool = card.Activity.Detail
		return view
	}
	view.When = page.T("overview.v4.finished_at", page.Clock(card.LastActivity))
	if card.Running {
		view.When = page.T("overview.v4.idle_since", page.Clock(card.LastActivity))
	}
	return view
}

func cardState(page web.Page, card application.AgentCard, waiting bool) (string, string) {
	switch {
	case waiting || card.Running && card.Activity.Kind == activityWait:
		return page.T(keyActivityPrefix + activityWait), "is-waiting"
	case !card.Running:
		return page.T(keyStatusFinished), "is-finished"
	case card.Activity.Kind == application.ActivityReplied:
		return page.T("overview.v4.idle"), "is-idle"
	}
	return page.T(keyActivityPrefix + card.Activity.Kind), "is-working"
}

func overviewCompanion(page web.Page, ov application.Overview, chat ChatPanelResult, waiting int) companionView {
	view := newCompanionCard(page, ov.Companion, chat, "ov4-companion ws-companion", false)
	view.Title = page.T("overview.v4.companion", view.Name)
	view.Name, view.Watching = "", ""
	view.Bubble = bubbleLine(page, ov, waiting)
	if view.BubbleHref == "" {
		view.BubbleLink = ""
	}
	return view
}

func bubbleLine(page web.Page, ov application.Overview, waiting int) string {
	var lines []string
	if waiting > 0 {
		lines = append(lines, page.Count(waiting, "overview.v4.bubble.waiting.one", "overview.v4.bubble.waiting.other"))
	}
	lines = append(lines,
		page.T("overview.v4.bubble.today", page.Compact(ov.Today.Tokens), usageCostOf(page, ov.Today).text(page)),
		bubbleWork(page, ov))
	if ov.Budget.Level != 0 {
		lines = append(lines, page.T("overview.v4.bubble.budget."+levelName(ov.Budget.Level)))
	}
	return strings.Join(lines, " ")
}

func bubbleWork(page web.Page, ov application.Overview) string {
	if ov.WorkingCount == 0 {
		return page.T("overview.v4.bubble.nobody")
	}
	agents := page.Count(ov.WorkingCount, "overview.v4.bubble.agents.one", "overview.v4.bubble.agents.other")
	tickets := ov.Tickets[:min(len(ov.Tickets), maxBubbleTicket)]
	if len(tickets) == 0 {
		return page.T("overview.v4.bubble.at_work", agents)
	}
	return page.T("overview.v4.bubble.at_work_on", agents, strings.Join(tickets, ", "))
}

func chatResultFromWaitingLeads(leads []WaitingLead) ChatPanelResult {
	if len(leads) == 0 {
		return ChatPanelResult{}
	}
	res := ChatPanelResult{
		WaitingCLI:       make(map[string]bool, len(leads)),
		LeadByCLISession: make(map[string]string, len(leads)),
	}
	for _, wl := range leads {
		key := wl.CLISessionID
		if key == "" {
			key = wl.LeadID
		}
		res.WaitingCLI[key] = true
		res.LeadByCLISession[key] = wl.LeadID
	}
	return res
}

func waitingSummary(waitingAgentIDs []string, waitingLeads []WaitingLead) (int, string) {
	seen := make(map[string]struct{}, len(waitingAgentIDs)+len(waitingLeads))
	for _, id := range waitingAgentIDs {
		if id != "" {
			seen[id] = struct{}{}
		}
	}
	var leadIDs []string
	for _, wl := range waitingLeads {
		key := wl.CLISessionID
		if key == "" {
			key = "lead:" + wl.LeadID
		}
		seen[key] = struct{}{}
		if wl.LeadID != "" {
			leadIDs = append(leadIDs, wl.LeadID)
		}
	}
	switch {
	case len(leadIDs) > 0:
		return len(seen), workspacePath + "?lead=" + url.QueryEscape(slices.Min(leadIDs))
	case len(seen) > 0:
		return len(seen), workspacePath
	}
	return 0, ""
}

func sourceStatusViews(page web.Page, sources []application.DataSource, now time.Time) ([]sourceStatusView, string) {
	out := make([]sourceStatusView, 0, len(sources))
	var newest time.Time
	for _, s := range sources {
		stateKey := "overview.v2.source.missing"
		if s.Available {
			stateKey = "source.reading"
		}
		title := s.Path
		if !s.LastActivity.IsZero() {
			title = s.Path + dotSeparator + page.Dur(now.Sub(s.LastActivity))
			if s.LastActivity.After(newest) {
				newest = s.LastActivity
			}
		}
		out = append(out, sourceStatusView{
			Name:       sourceDisplayName(s),
			Title:      title,
			Available:  s.Available,
			StateLabel: page.T(stateKey),
		})
	}
	lastSync := ""
	if !newest.IsZero() {
		lastSync = page.T("overview.v2.source.last", page.Dur(now.Sub(newest)))
	}
	return out, lastSync
}

func sourceDisplayName(s application.DataSource) string {
	switch s.Kind {
	case application.SourceKindClaude:
		return "Claude Code"
	case application.SourceKindAgy:
		return "agy"
	default:
		return s.Name
	}
}

func formatAmount(value float64) string {
	if value <= 0 {
		return ""
	}
	return strconv.FormatFloat(value, 'f', -1, 64)
}

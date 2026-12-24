package api

import (
	"net/url"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

type contextRow struct {
	Label string
	Value string
}

type auditRowView struct {
	Time    string
	Outcome string
	Tool    string
	Summary string
	Text    string
}

type contextView struct {
	Rows         []contextRow
	HistoryHref  string
	ShowAudit    bool
	Audit        []auditRowView
	AuditTotal   int
	AuditPartial bool
}

type contextFacts struct {
	project   string
	source    string
	branch    string
	ticket    string
	model     string
	started   time.Time
	tokens    int64
	historyID string
}

func contextFor(page web.Page, redact func(string) string, data pageData) contextView {
	view := contextView{}
	switch {
	case data.selectedID != "":
		info, _ := findSession(data.sessions, data.selectedID)
		facts := leadFacts(page, info, recordedFor(data.recorded, info.CLISessionID))
		view.Rows = facts.rows(page)
		view.HistoryHref = historyHref(facts.historyID)
		view.ShowAudit = true
		entries := dedupeAuditByRequest(data.audit.Entries)
		view.AuditTotal = len(entries)
		view.Audit = auditRows(page, redact, recentAuditEntries(entries, recentAuditRows))
		view.AuditPartial = data.audit.Partial
	case data.agent != nil:
		facts := agentFacts(*data.agent)
		view.Rows = facts.rows(page)
		view.HistoryHref = historyHref(facts.historyID)
	}
	return view
}

func leadFacts(page web.Page, info application.SessionInfo, recorded *application.RecordedAgent) contextFacts {
	facts := contextFacts{
		project: info.Project,
		source:  application.SourceClaudeCode,
		model:   modelOrStarting(page, info.Model),
		started: info.StartedAt,
	}
	if recorded != nil {
		facts.branch = recorded.Branch
		facts.ticket = recorded.Ticket
		facts.tokens = recorded.Tokens
		facts.historyID = recorded.ID
	}
	return facts
}

func agentFacts(agent application.RecordedAgent) contextFacts {
	return contextFacts{
		project:   agent.Project,
		source:    agent.Source,
		branch:    agent.Branch,
		ticket:    agent.Ticket,
		model:     agent.Model,
		started:   agent.FirstSeen,
		tokens:    agent.Tokens,
		historyID: agent.ID,
	}
}

func (f contextFacts) rows(page web.Page) []contextRow {
	candidates := []contextRow{
		{Label: page.T("chat.context.project"), Value: f.project},
		{Label: page.T("chat.context.source"), Value: sourceLabel(page, f.source)},
		{Label: page.T("chat.context.branch"), Value: f.branch},
		{Label: page.T("chat.context.ticket"), Value: f.ticket},
		{Label: page.T("chat.context.model"), Value: f.model},
		{Label: page.T("chat.context.started"), Value: startedValue(page, f.started)},
		{Label: page.T("chat.context.tokens"), Value: tokensValue(page, f.tokens)},
	}
	rows := make([]contextRow, 0, len(candidates))
	for _, row := range candidates {
		if row.Value != "" {
			rows = append(rows, row)
		}
	}
	return rows
}

func sourceLabel(page web.Page, source string) string {
	if source == "" {
		return ""
	}
	return page.T(sourceKeyPrefix + source)
}

func startedValue(page web.Page, t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return page.DateTime(t)
}

func tokensValue(page web.Page, tokens int64) string {
	if tokens <= 0 {
		return ""
	}
	return page.Num(tokens)
}

func historyHref(agentID string) string {
	if agentID == "" {
		return ""
	}
	return "/history?selected=" + url.QueryEscape(agentID)
}

func auditRows(page web.Page, redact func(string) string, entries []domain.AuditEntry) []auditRowView {
	out := make([]auditRowView, 0, len(entries))
	for _, e := range entries {
		row := auditRowView{
			Time:    page.Clock(e.At),
			Outcome: labelOr(page.T, prefixAuditOutcome, string(e.Outcome)),
			Tool:    e.Tool,
			Summary: redact(e.Summary),
		}
		row.Text = joinDot(row.Time, row.Outcome, row.Tool, row.Summary)
		out = append(out, row)
	}
	return out
}

package api

import (
	"strings"
	"unicode"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	recentAuditRows  = 10
	recentAuditFetch = recentAuditRows * 3
	dotIdle          = "is-idle"
	dotBusy          = "is-busy"
	dotWaiting       = "is-waiting"
	dotStopped       = "is-stopped"
	dotStarting      = "is-starting"
	dotUnknown       = "is-unknown"
)

type pageData struct {
	sessions   []application.SessionInfo
	projects   []domain.Project
	models     []string
	audit      application.AuditPage
	selectedID string
}

type leadLinkView struct {
	ID         string
	Project    string
	Model      string
	StateClass string
	StateLabel string
	Selected   bool
}

type selectedLeadView struct {
	ID         string
	Project    string
	Model      string
	Dir        string
	State      string
	StateLabel string
}

type auditRowView struct {
	Time    string
	Outcome string
	Tool    string
	Summary string
}

type modelOption struct {
	Value string
	Label string
}

type chatPageView struct {
	web.Page
	Leads        []leadLinkView
	Projects     []string
	Models       []modelOption
	Selected     *selectedLeadView
	Audit        []auditRowView
	AuditPartial bool
	Labels       string
	MaxLength    int
	MessagesURL  string
	StreamURL    string
	StopURL      string
	DecisionBase string
}

func newChatPageView(page web.Page, redact func(string) string, data pageData) chatPageView {
	view := chatPageView{
		Page:         page,
		Leads:        leadLinks(page, data.sessions, data.selectedID),
		Projects:     projectNames(data.projects),
		Models:       modelOptions(data.models),
		Audit:        auditRows(page, redact, recentAuditEntries(dedupeAuditByRequest(data.audit.Entries), recentAuditRows)),
		AuditPartial: data.audit.Partial,
		MaxLength:    application.MaxMessageRunes,
		Labels:       chatLabelsJSON(page),
	}
	if info, ok := findSession(data.sessions, data.selectedID); ok {
		view.selectLead(page, info)
	}
	return view
}

func (v *chatPageView) selectLead(page web.Page, info application.SessionInfo) {
	base := "/api/leads/" + info.ID
	v.Selected = &selectedLeadView{
		ID:         info.ID,
		Project:    info.Project,
		Model:      modelOrStarting(page, info.Model),
		Dir:        info.Dir,
		State:      string(info.State),
		StateLabel: labelOr(page.T, prefixState, string(info.State)),
	}
	v.MessagesURL = base + "/messages"
	v.StreamURL = base + "/events"
	v.StopURL = base + "/stop"
	v.DecisionBase = base
}

func findSession(sessions []application.SessionInfo, id string) (application.SessionInfo, bool) {
	if id == "" {
		return application.SessionInfo{}, false
	}
	for _, s := range sessions {
		if s.ID == id {
			return s, true
		}
	}
	return application.SessionInfo{}, false
}

func leadLinks(page web.Page, sessions []application.SessionInfo, selectedID string) []leadLinkView {
	out := make([]leadLinkView, 0, len(sessions))
	for _, s := range sessions {
		out = append(out, leadLinkView{
			ID:         s.ID,
			Project:    s.Project,
			Model:      modelOrStarting(page, s.Model),
			StateClass: stateDotClass(string(s.State)),
			StateLabel: labelOr(page.T, prefixState, string(s.State)),
			Selected:   s.ID == selectedID,
		})
	}
	return out
}

func modelOrStarting(page web.Page, model string) string {
	if label := capitalizeModel(model); label != "" {
		return label
	}
	return page.T(prefixState + string(domain.StateStarting))
}

func capitalizeModel(model string) string {
	runes := []rune(strings.TrimSpace(model))
	if len(runes) == 0 {
		return ""
	}
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

func projectNames(projects []domain.Project) []string {
	names := make([]string, 0, len(projects))
	for _, p := range projects {
		names = append(names, p.Name)
	}
	return names
}

func modelOptions(models []string) []modelOption {
	options := make([]modelOption, 0, len(models))
	for _, m := range models {
		options = append(options, modelOption{Value: m, Label: capitalizeModel(m)})
	}
	return options
}

type auditRequestKey struct {
	sessionID string
	requestID string
}

func dedupeAuditByRequest(entries []domain.AuditEntry) []domain.AuditEntry {
	seen := make(map[auditRequestKey]struct{}, len(entries))
	out := make([]domain.AuditEntry, 0, len(entries))
	for _, e := range entries {
		if e.RequestID != "" {
			key := auditRequestKey{sessionID: e.SessionID, requestID: e.RequestID}
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
		}
		out = append(out, e)
	}
	return out
}

func auditRows(page web.Page, redact func(string) string, entries []domain.AuditEntry) []auditRowView {
	out := make([]auditRowView, 0, len(entries))
	for _, e := range entries {
		out = append(out, auditRowView{
			Time:    page.Clock(e.At),
			Outcome: labelOr(page.T, prefixAuditOutcome, string(e.Outcome)),
			Tool:    e.Tool,
			Summary: redact(e.Summary),
		})
	}
	return out
}

func labelOr(translate func(string, ...any) string, prefix, value string) string {
	key := prefix + value
	if label := translate(key); label != key {
		return label
	}
	return value
}

func stateDotClass(state string) string {
	switch state {
	case string(domain.StateIdle):
		return dotIdle
	case string(domain.StateBusy):
		return dotBusy
	case string(domain.StateWaitingApproval):
		return dotWaiting
	case string(domain.StateStopped):
		return dotStopped
	case string(domain.StateStarting):
		return dotStarting
	}
	return dotUnknown
}

package api

import (
	"html/template"
	"net/url"
	"strings"
	"unicode"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	recentAuditRows   = 10
	recentAuditFetch  = recentAuditRows * 3
	dotIdle           = "is-idle"
	dotBusy           = "is-busy"
	dotWaiting        = "is-waiting"
	dotStopped        = "is-stopped"
	dotStarting       = "is-starting"
	dotUnknown        = "is-unknown"
	modeLead          = "lead"
	modeAgent         = "agent"
	modeNew           = "new"
	modeEmpty         = "empty"
	sourceKeyPrefix   = "chat.source."
	prefixAgentStatus = "chat.agent_status."
)

type chipView struct {
	Text  string
	Class string
}

type modelOption struct {
	Value string
	Label string
}

type conversationView struct {
	Mode          string
	Title         string
	ModelLabel    string
	Chips         []chipView
	WorkspaceHref string
	ViewOnlyNote  string
	ReadOnly      bool
	ID            string
	State         string
	StateLabel    string
	MessagesURL   string
	StreamURL     string
	StopURL       string
	DecisionBase  string
	Projects      []string
	Models        []modelOption
}

type chatPageView struct {
	web.Page
	Groups       []threadGroupView
	Conversation conversationView
	Context      contextView
	Labels       string
	MaxLength    int
}

type conversationBody struct {
	Conversation conversationView
	T            func(key string, args ...any) string
	Labels       string
	MaxLength    int
	LeadHref     string
	NewHref      string
	Footer       template.HTML
}

func (v chatPageView) Body() conversationBody {
	return conversationBody{Conversation: v.Conversation, T: v.T, Labels: v.Labels, MaxLength: v.MaxLength, LeadHref: leadsHref}
}

func newChatPageView(page web.Page, redact func(string) string, data pageData) chatPageView {
	view := chatPageView{
		Page:      page,
		Groups:    threadGroups(page, data),
		MaxLength: application.MaxMessageRunes,
		Labels:    chatLabelsJSON(page),
	}
	view.Conversation = conversationFor(page, data)
	view.Conversation.ReadOnly = data.viewOnly
	view.Context = contextFor(page, redact, data)
	return view
}

func conversationFor(page web.Page, data pageData) conversationView {
	switch {
	case data.selectedID != "":
		return leadConversation(page, data)
	case data.agent != nil:
		return agentConversation(page, *data.agent)
	case data.showNew:
		return conversationView{Mode: modeNew, Title: page.T("chat.new.heading"), Projects: projectNames(data.projects), Models: modelOptions(data.models)}
	}
	return conversationView{Mode: modeEmpty, Title: page.T("chat.page.title")}
}

func leadConversation(page web.Page, data pageData) conversationView {
	info, _ := findSession(data.sessions, data.selectedID)
	model := modelOrStarting(page, info.Model)
	base := "/api/leads/" + info.ID
	view := conversationView{
		Mode:         modeLead,
		Title:        page.T("chat.page.lead_title", model),
		ModelLabel:   model,
		ID:           info.ID,
		State:        string(info.State),
		StateLabel:   labelOr(page.T, prefixState, string(info.State)),
		MessagesURL:  base + "/messages",
		StreamURL:    base + "/events",
		StopURL:      base + "/stop",
		DecisionBase: base,
	}
	view.Chips = chipsOf(
		chipView{Text: info.Project},
		chipView{Text: sourceText(page, application.SourceClaudeCode)},
	)
	if agent := recordedFor(data.recorded, info.CLISessionID); agent != nil {
		view.WorkspaceHref = workspaceAgentHref(agent.ID)
	}
	return view
}

func agentConversation(page web.Page, agent application.RecordedAgent) conversationView {
	return conversationView{
		Mode:          modeAgent,
		Title:         agentTitle(page, agent),
		ID:            agent.ID,
		MessagesURL:   "/api/agents/" + url.PathEscape(agent.ID) + "/messages",
		StreamURL:     "/api/events?agent=" + url.QueryEscape(agent.ID),
		ViewOnlyNote:  page.T("chat.page.view_only"),
		WorkspaceHref: workspaceAgentHref(agent.ID),
		Chips: chipsOf(
			chipView{Text: agent.Project},
			chipView{Text: sourceText(page, agent.Source)},
			chipView{Text: labelOr(page.T, prefixAgentStatus, agent.Status)},
		),
	}
}

func recordedFor(agents []application.RecordedAgent, id string) *application.RecordedAgent {
	if id == "" {
		return nil
	}
	for i := range agents {
		if agents[i].ID == id {
			return &agents[i]
		}
	}
	return nil
}

func agentTitle(page web.Page, agent application.RecordedAgent) string {
	if strings.TrimSpace(agent.Description) != "" {
		return agent.Description
	}
	return page.T(keyLeadProjectTitle, agent.Project)
}

func sourceText(page web.Page, source string) string {
	return strings.ReplaceAll(labelOr(page.T, sourceKeyPrefix, source), "_", " ")
}

func chipsOf(chips ...chipView) []chipView {
	out := make([]chipView, 0, len(chips))
	for _, c := range chips {
		if c.Text != "" {
			out = append(out, c)
		}
	}
	return out
}

func workspaceAgentHref(id string) string {
	return "/workspace?agent=" + url.QueryEscape(id)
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

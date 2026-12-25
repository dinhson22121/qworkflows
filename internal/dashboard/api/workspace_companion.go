package api

import (
	"encoding/json"
	"html/template"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const bundledModelURL = "/static/models/companion.vrm"

type CompanionCharacter struct {
	URL    string
	Credit string
}

func (c CompanionCharacter) ModelURL() string {
	if c.URL == "" {
		return bundledModelURL
	}
	return c.URL
}

func (c CompanionCharacter) FallbackURL() string {
	if c.URL == "" {
		return ""
	}
	return bundledModelURL
}

type companionView struct {
	Character    CompanionCharacter
	CreditLabel  string
	Title        string
	StateLabel   string
	Situation    string
	Work         string
	FailedAt     string
	Bubble       string
	BubbleHref   string
	BubbleLink   string
	Name         string
	Watching     string
	Labels       string
	PlayLabel    string
	PauseLabel   string
	SectionClass string
	HeadingID    string
	SubtitleID   string
	BubbleID     string
	WatchingID   string
	ToggleID     string
	Compact      bool
	Message      *messageView

	MessageOutside bool
}

func companionViewFor(page web.Page, companion application.Companion, chat ChatPanelResult) companionView {
	view := newCompanionCard(page, companion, chat, "ws-card ws-companion", false)
	view.Message = newMessageView(page)
	return view
}

func newCompanionCard(page web.Page, companion application.Companion, chat ChatPanelResult, sectionClass string, compact bool) companionView {
	view := companionView{
		Title:        page.T(wsKeyCompanionTitle),
		CreditLabel:  page.T("ws.companion.credit"),
		StateLabel:   page.T(wsKeyCompanionState + string(companion.State)),
		Situation:    string(companion.Situation),
		Work:         companion.Work,
		FailedAt:     failureStamp(companion.FailedAt),
		Name:         page.T(wsKeyCompanionName),
		Watching:     page.Count(companion.Watching, wsKeyCompanionWatch+"one", wsKeyCompanionWatch+"other"),
		Labels:       companionLabelsJSON(page),
		PlayLabel:    page.T("ws.companion.play"),
		PauseLabel:   page.T("ws.companion.pause"),
		SectionClass: sectionClass,
		HeadingID:    "h-companion",
		SubtitleID:   "ws-companion-subtitle",
		BubbleID:     "ws-companion-bubble",
		WatchingID:   "ws-companion-watching",
		ToggleID:     "ws-companion-toggle",
		Compact:      compact,
	}
	if leadID, ok := waitingLead(chat); ok {
		view.StateLabel = page.T(wsKeyCompanionState + string(application.CompanionNeeds))
		view.Situation = string(application.SituationWaiting)
		view.Work = ""
		view.Bubble = page.T(wsKeyCompanionAsk)
		view.BubbleHref = leadHref(leadID)
		view.BubbleLink = page.T(wsKeyCompanionOpen)
		return view
	}
	view.Bubble = companionMessage(page, companion)
	if companion.State == application.CompanionNeeds {
		view.BubbleHref = workspaceHref(companion.Agent.ID, chat.LeadByCLISession)
		view.BubbleLink = page.T(wsKeyCompanionOpen)
	}
	return view
}

func failureStamp(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return strconv.FormatInt(at.UnixMilli(), 10)
}

var companionLabelKeys = map[string]string{
	"zoomIn":  "companion.zoom_in",
	"zoomOut": "companion.zoom_out",
	"reset":   "companion.reset",
	"play":    "companion.play",
	"pause":   "companion.pause",
	"stage":   "companion.stage",
}

func companionLabelsJSON(page web.Page) string {
	labels := make(map[string]string, len(companionLabelKeys))
	for name, key := range companionLabelKeys {
		labels[name] = page.T(key)
	}
	data, _ := json.Marshal(labels)
	return string(data)
}

func waitingLead(chat ChatPanelResult) (string, bool) {
	cliIDs := make([]string, 0, len(chat.WaitingCLI))
	for cliID, waiting := range chat.WaitingCLI {
		if waiting {
			cliIDs = append(cliIDs, cliID)
		}
	}
	sort.Strings(cliIDs)
	for _, cliID := range cliIDs {
		if leadID := chat.LeadByCLISession[cliID]; leadID != "" {
			return leadID, true
		}
	}
	return "", false
}

func leadHref(leadID string) string {
	return chatPath + "?" + queryLead + "=" + url.QueryEscape(leadID)
}

const companionCardFragment = "companion-card"

func RenderCompanionCard(renderer *web.Renderer, page web.Page, companion application.Companion, chat ChatPanelResult, character CompanionCharacter) (template.HTML, error) {
	view := newCompanionCard(page, companion, chat, "", true)
	view.Character = character
	return renderer.RenderFragment(companionCardFragment, view)
}

func companionMessage(page web.Page, companion application.Companion) string {
	key := wsKeyCompanionLines + string(companion.Situation) + "." + strconv.Itoa(companion.Variant)
	switch companion.Situation {
	case application.SituationWaiting, application.SituationFinished:
		return page.T(key, agentDisplayName(page, companion.Agent))
	case application.SituationWorking:
		return page.T(key, agentDisplayName(page, companion.Agent), lowerFirst(page.T(keyActivityPrefix+companion.Agent.Activity.Kind)))
	default:
		return page.T(key)
	}
}

func agentDisplayName(page web.Page, agent application.WorkspaceAgent) string {
	return strings.TrimSpace(typeLabel(page, agent.Type) + " " + agentModelLabel(page, agent.Model, agent.Family))
}

func lowerFirst(text string) string {
	runes := []rune(text)
	if len(runes) == 0 {
		return ""
	}
	return strings.ToLower(string(runes[0])) + string(runes[1:])
}

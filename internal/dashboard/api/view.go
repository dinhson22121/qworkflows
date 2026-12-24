package api

import (
	"net/url"
	"strings"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	chatPath        = "/chat"
	projectTimeForm = "01/02 15:04"
	maxUnpricedNote = 3
)

type overviewView struct {
	web.Page
	HasRunning    bool
	StateChip     string
	RunningValue  string
	RunningNote   string
	WaitingValue  string
	WaitingNote   string
	WaitingHref   string
	WaitingLink   string
	UnpricedValue string
	UnpricedWarn  bool
	UnpricedNote  string
	FloorBadge    string
	FloorOverflow string
	Desks         []floorDeskView
	Sources       []sourceStatusView
	LastSync      string
	Companion     companionView
	Projects      []recentProjectView
}

type floorDeskView struct {
	SlotClass   string
	Href        string
	Type        string
	Model       string
	ModelID     string
	FamilyClass string
	Activity    activityView
}

type sourceStatusView struct {
	Name         string
	Path         string
	Available    bool
	StateLabel   string
	LastActivity string
}

type recentProjectView struct {
	Name        string
	LastActive  string
	ChatHref    string
	HistoryHref string
}

func newOverviewView(page web.Page, ov application.Overview, chat ChatPanelResult, now time.Time) overviewView {
	waitingCount, waitingHref := waitingSummary(ov, chat)
	unpricedVal, unpricedNote, unpricedWarn := unpricedSummary(page, ov.UnpricedModels)
	sources, lastSync := sourceStatusViews(page, ov.Sources, now)
	return overviewView{
		Page:          page,
		HasRunning:    ov.RunningCount > 0,
		StateChip:     stateChipLabel(page, ov.RunningCount),
		RunningValue:  page.T("overview.v2.running.value", ov.RunningCount),
		RunningNote:   runningNoteLabel(page, ov),
		WaitingValue:  page.T("overview.v2.waiting.value", waitingCount),
		WaitingNote:   waitingNoteLabel(page, waitingCount),
		WaitingHref:   waitingHref,
		WaitingLink:   page.T("overview.v2.waiting.open"),
		UnpricedValue: unpricedVal,
		UnpricedWarn:  unpricedWarn,
		UnpricedNote:  unpricedNote,
		FloorBadge:    floorBadgeLabel(page, len(ov.Desks)),
		FloorOverflow: floorOverflowLabel(page, ov.OverflowAgents),
		Desks:         floorDeskViews(page, ov.Desks, now),
		Sources:       sources,
		LastSync:      lastSync,
		Companion:     newCompanionCard(page, ov.Companion, chat, "ov-card ov-companion", true),
		Projects:      recentProjectViews(page, ov.Projects),
	}
}

func stateChipLabel(page web.Page, running int) string {
	if running == 0 {
		return page.T("overview.v2.state.idle")
	}
	return page.T("overview.v2.running.value", running)
}

func runningNoteLabel(page web.Page, ov application.Overview) string {
	if ov.RunningCount == 0 {
		return page.T("overview.v2.running.empty")
	}
	return page.T(
		keyKPIRunningNote,
		page.Count(ov.LeadCount, keyCountLeadOne, keyCountLeadOther),
		page.Count(ov.SubagentCount, keyCountSubOne, keyCountSubOther),
	)
}

func waitingSummary(ov application.Overview, chat ChatPanelResult) (int, string) {
	leadWaiting := 0
	for _, waiting := range chat.WaitingCLI {
		if waiting {
			leadWaiting++
		}
	}
	total := max(ov.WaitingCount, leadWaiting)
	if leadID, ok := waitingLead(chat); ok {
		return total, chatPath + "?lead=" + url.QueryEscape(leadID)
	}
	if total > 0 {
		return total, workspacePath
	}
	return 0, ""
}

func waitingNoteLabel(page web.Page, waiting int) string {
	if waiting == 0 {
		return page.T("overview.v2.waiting.empty")
	}
	return page.T("overview.v2.waiting.pending")
}

func unpricedSummary(page web.Page, models []string) (value, note string, warn bool) {
	if len(models) == 0 {
		return page.T("overview.v2.unpriced.all"), page.T("overview.v2.unpriced.all_note"), false
	}
	shown := models
	if len(shown) > maxUnpricedNote {
		shown = models[:maxUnpricedNote]
	}
	note = strings.Join(shown, ", ")
	if extra := len(models) - len(shown); extra > 0 {
		note += " " + page.T("overview.v2.floor.more", extra)
	}
	return page.Count(len(models), "overview.v2.unpriced.one", "overview.v2.unpriced.other"), note, true
}

func floorBadgeLabel(page web.Page, occupied int) string {
	if occupied == 0 {
		return page.T("overview.v2.floor.standby")
	}
	return page.T("overview.v2.floor.desks", occupied)
}

func floorOverflowLabel(page web.Page, overflow int) string {
	if overflow <= 0 {
		return ""
	}
	return page.T("overview.v2.floor.more", overflow)
}

func floorDeskViews(page web.Page, desks []application.FloorDesk, now time.Time) []floorDeskView {
	out := make([]floorDeskView, 0, len(desks))
	for _, d := range desks {
		out = append(out, floorDeskView{
			SlotClass:   "ov-desk-" + string(rune('0'+d.Slot)),
			Href:        chatPath + "?agent=" + url.QueryEscape(d.ID),
			Type:        typeLabel(page, d.Type),
			Model:       agentModelLabel(page, d.Model, d.Family),
			ModelID:     d.Model,
			FamilyClass: familyClass(d.Family),
			Activity:    activityOf(page, d.Activity, now),
		})
	}
	return out
}

func sourceStatusViews(page web.Page, sources []application.DataSource, now time.Time) ([]sourceStatusView, string) {
	out := make([]sourceStatusView, 0, len(sources))
	var newest time.Time
	for _, s := range sources {
		stateKey := "overview.v2.source.missing"
		if s.Available {
			stateKey = "source.reading"
		}
		lastAct := ""
		if !s.LastActivity.IsZero() {
			lastAct = page.Dur(now.Sub(s.LastActivity))
			if s.LastActivity.After(newest) {
				newest = s.LastActivity
			}
		}
		out = append(out, sourceStatusView{
			Name:         sourceDisplayName(s),
			Path:         s.Path,
			Available:    s.Available,
			StateLabel:   page.T(stateKey),
			LastActivity: lastAct,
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

func recentProjectViews(page web.Page, projects []application.RecentProject) []recentProjectView {
	out := make([]recentProjectView, 0, len(projects))
	for _, p := range projects {
		chatHref := ""
		if p.LatestLeadID != "" {
			chatHref = chatPath + "?agent=" + url.QueryEscape(p.LatestLeadID)
		}
		out = append(out, recentProjectView{
			Name:        p.Name,
			LastActive:  page.T("overview.v2.projects.active", p.LastActivity.Local().Format(projectTimeForm)),
			ChatHref:    chatHref,
			HistoryHref: historyPath + "?project=" + url.QueryEscape(p.Name),
		})
	}
	return out
}

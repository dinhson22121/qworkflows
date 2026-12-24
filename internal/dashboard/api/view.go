package api

import (
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	chatPath        = "/chat"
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
	Title       string
	Type        string
	Model       string
	ModelID     string
	FamilyClass string
	Activity    activityView
}

type sourceStatusView struct {
	Name       string
	Path       string
	Title      string
	Available  bool
	StateLabel string
}

type recentProjectView struct {
	Name        string
	LastActive  string
	ChatHref    string
	HistoryHref string
}

func newOverviewView(page web.Page, ov application.Overview, waitingLeads []WaitingLead, now time.Time) overviewView {
	chat := chatResultFromWaitingLeads(waitingLeads)
	waitingCount, waitingHref := waitingSummary(ov.WaitingAgentIDs, waitingLeads)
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

func waitingSummary(waitingAgentIDs []string, waitingLeads []WaitingLead) (int, string) {
	seen := make(map[string]struct{}, len(waitingAgentIDs)+len(waitingLeads))
	for _, id := range waitingAgentIDs {
		if id != "" {
			seen[id] = struct{}{}
		}
	}
	leadIDs := make([]string, 0, len(waitingLeads))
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
	sort.Strings(leadIDs)
	if len(leadIDs) > 0 {
		return len(seen), chatPath + "?lead=" + url.QueryEscape(leadIDs[0])
	}
	if len(seen) > 0 {
		return len(seen), workspacePath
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
		role := typeLabel(page, d.Type)
		model := agentModelLabel(page, d.Model, d.Family)
		act := activityOf(page, d.Activity, now)
		out = append(out, floorDeskView{
			SlotClass:   "ov-desk-" + string(rune('0'+d.Slot)),
			Href:        chatPath + "?agent=" + url.QueryEscape(d.ID),
			Title:       strings.TrimSpace(role + " " + model + " · " + act.Label),
			Type:        role,
			Model:       model,
			ModelID:     d.Model,
			FamilyClass: familyClass(d.Family),
			Activity:    act,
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
		title := s.Path
		if !s.LastActivity.IsZero() {
			title = s.Path + dotSeparator + page.Dur(now.Sub(s.LastActivity))
			if s.LastActivity.After(newest) {
				newest = s.LastActivity
			}
		}
		out = append(out, sourceStatusView{
			Name:       sourceDisplayName(s),
			Path:       s.Path,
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

func recentProjectViews(page web.Page, projects []application.RecentProject) []recentProjectView {
	out := make([]recentProjectView, 0, len(projects))
	for _, p := range projects {
		chatHref := ""
		if p.LatestLeadID != "" {
			chatHref = chatPath + "?agent=" + url.QueryEscape(p.LatestLeadID)
		}
		out = append(out, recentProjectView{
			Name:        p.Name,
			LastActive:  page.T("overview.v2.projects.active", page.DateTime(p.LastActivity)),
			ChatHref:    chatHref,
			HistoryHref: historyPath + "?project=" + url.QueryEscape(p.Name),
		})
	}
	return out
}

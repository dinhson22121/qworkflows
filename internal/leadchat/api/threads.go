package api

import (
	"slices"
	"strings"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	groupLeads  = "leads"
	groupRecent = "recent"
	leadsHref   = "/chat?lead="
	agentHref   = "/chat?agent="

	stoppedLeadLimit = 5
)

type threadView struct {
	LeadID     string
	Href       string
	Title      string
	Meta       string
	Search     string
	StateClass string
	State      string
	Project    string
	StateLabel string
	Time       string
	Selected   bool
}

type threadGroupView struct {
	ID        string
	Title     string
	Empty     string
	Threads   []threadView
	More      []threadView
	MoreLabel string
}

func threadGroups(page web.Page, data pageData) []threadGroupView {
	managed := cliSessionMap(data.sessions)
	visible, hidden := leadThreads(page, data)
	group := threadGroupView{
		ID:      groupLeads,
		Title:   page.T("chat.threads.leads"),
		Empty:   page.T("chat.threads.leads_empty"),
		Threads: visible,
		More:    hidden,
	}
	if len(hidden) > 0 {
		group.MoreLabel = page.T("chat.threads.more", len(hidden))
	}
	return []threadGroupView{
		group,
		{
			ID:      groupRecent,
			Title:   page.T("chat.threads.recent"),
			Empty:   page.T("chat.threads.recent_empty"),
			Threads: recentThreads(page, data, managed),
		},
	}
}

// leadThreads lists every active lead, then the newest stopped ones; older stopped leads go behind "show more".
func leadThreads(page web.Page, data pageData) (visible, hidden []threadView) {
	sessions := slices.Clone(data.sessions)
	slices.SortStableFunc(sessions, compareLeads)
	shownStopped := 0
	for _, s := range sessions {
		view := leadThread(page, s, data.selectedID)
		if s.State != domain.StateStopped {
			visible = append(visible, view)
			continue
		}
		if shownStopped < stoppedLeadLimit {
			visible = append(visible, view)
			shownStopped++
			continue
		}
		hidden = append(hidden, view)
	}
	return visible, hidden
}

func leadThread(page web.Page, s application.SessionInfo, selectedID string) threadView {
	title := s.Title
	if title == "" {
		title = joinDot(s.Project, page.DateTime(s.StartedAt))
	}
	state := labelOr(page.T, prefixState, string(s.State))
	meta := joinDot(s.Project, state, page.DateTime(s.StartedAt))
	return threadView{
		LeadID:     s.ID,
		Href:       leadsHref + s.ID,
		Title:      title,
		Meta:       meta,
		Search:     searchText(title, s.Project),
		StateClass: stateDotClass(string(s.State)),
		State:      string(s.State),
		Project:    s.Project,
		StateLabel: state,
		Time:       page.DateTime(s.StartedAt),
		Selected:   s.ID == selectedID,
	}
}

func compareLeads(a, b application.SessionInfo) int {
	if wa, wb := isWaiting(a), isWaiting(b); wa != wb {
		if wa {
			return -1
		}
		return 1
	}
	return b.StartedAt.Compare(a.StartedAt)
}

func recentThreads(page web.Page, data pageData, managed map[string]string) []threadView {
	agents := make([]application.RecordedAgent, 0, len(data.recorded))
	for _, a := range data.recorded {
		if _, isLead := managed[a.ID]; !isLead {
			agents = append(agents, a)
		}
	}
	slices.SortStableFunc(agents, func(a, b application.RecordedAgent) int {
		return b.LastActivity.Compare(a.LastActivity)
	})
	agents = agents[:min(len(agents), recentLimit)]
	out := make([]threadView, 0, len(agents))
	for _, a := range agents {
		title := agentTitle(a)
		meta := joinDot(a.Model, page.DateTime(a.FirstSeen))
		out = append(out, threadView{
			Href:     agentHref + a.ID,
			Title:    title,
			Meta:     meta,
			Search:   searchText(title, a.Project, a.Ticket, a.Branch),
			Selected: data.agent != nil && data.agent.ID == a.ID,
		})
	}
	return out
}

func searchText(parts ...string) string {
	return strings.ToLower(strings.Join(parts, " "))
}

func joinDot(parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), " · ")
}

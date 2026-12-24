package api

import (
	"slices"
	"strings"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	groupLeads  = "leads"
	groupRecent = "recent"
	leadsHref   = "/chat?lead="
	agentHref   = "/chat?agent="
)

type threadView struct {
	LeadID     string
	Href       string
	Title      string
	Meta       string
	Search     string
	StateClass string
	Selected   bool
}

type threadGroupView struct {
	ID      string
	Title   string
	Empty   string
	Threads []threadView
}

func threadGroups(page web.Page, data pageData) []threadGroupView {
	managed := cliSessionMap(data.sessions)
	return []threadGroupView{
		{
			ID:      groupLeads,
			Title:   page.T("chat.threads.leads"),
			Empty:   page.T("chat.threads.leads_empty"),
			Threads: leadThreads(page, data),
		},
		{
			ID:      groupRecent,
			Title:   page.T("chat.threads.recent"),
			Empty:   page.T("chat.threads.recent_empty"),
			Threads: recentThreads(data, managed),
		},
	}
}

func leadThreads(page web.Page, data pageData) []threadView {
	sessions := slices.Clone(data.sessions)
	slices.SortStableFunc(sessions, compareLeads)
	out := make([]threadView, 0, len(sessions))
	for _, s := range sessions {
		title := page.T("chat.page.lead_title", modelOrStarting(page, s.Model))
		state := labelOr(page.T, prefixState, string(s.State))
		out = append(out, threadView{
			LeadID:     s.ID,
			Href:       leadsHref + s.ID,
			Title:      title,
			Meta:       joinDot(s.Project, state),
			Search:     searchText(title, s.Project),
			StateClass: stateDotClass(string(s.State)),
			Selected:   s.ID == data.selectedID,
		})
	}
	return out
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

func recentThreads(data pageData, managed map[string]string) []threadView {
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
		out = append(out, threadView{
			Href:     agentHref + a.ID,
			Title:    title,
			Meta:     a.Model,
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

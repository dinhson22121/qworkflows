package api

import (
	"net/url"
	"strings"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	queryWork       = "work"
	graphRowLimit   = 2
	maxWatchedNames = 3
)

type hubView struct {
	Work  *hubWorkView
	Tabs  *hubTabsView
	Last  *hubLastView
	Links []hubLinkView
	Box   *messageView
}

type hubWorkView struct {
	Task       string
	Project    string
	Lead       *hubNodeView
	Subagents  []hubNodeView
	GraphClass string
	Hidden     string
	Steps      []hubStepView
	Console    []consoleLineView
}

type hubNodeView struct {
	Key    string
	Href   string
	Role   string
	Model  string
	State  string
	Class  string
	Family string
}

type hubStepView struct {
	Running bool
	Text    string
	Role    string
	Time    string
	Since   string
}

type hubTabsView struct {
	PrevHref string
	NextHref string
	Position string
}

type hubLastView struct {
	Task string
	Meta string
	Href string
}

type hubLinkView struct {
	Label  string
	Href   string
	Strong bool
}

type hubStatusView struct {
	Watching string
	Mood     string
	Latest   string
	LatestAt string
}

func newHubView(page web.Page, hub application.Hub, key string, chat ChatPanelResult, now time.Time) hubView {
	view := hubView{Box: newMessageView(page)}
	work, index := hub.Select(key)
	if work != nil {
		view.Work = hubWorkViewOf(page, *work, chat, now)
		view.Tabs = hubTabs(page, hub.Works, index)
		return view
	}
	if last := hub.Last; last != nil {
		view.Last = &hubLastView{
			Task: last.Task,
			Meta: joinNonEmpty(dotSeparator, last.Project, page.DateTime(last.At)),
			Href: historyPath + "?selected=" + url.QueryEscape(last.ID),
		}
	}
	return view
}

func hubWorkViewOf(page web.Page, work application.Work, chat ChatPanelResult, now time.Time) *hubWorkView {
	view := &hubWorkView{
		Task:       work.Task,
		Project:    work.Project,
		GraphClass: "is-row",
		Console:    consoleViews(page, work.Console),
	}
	if work.Lead != nil {
		lead := hubNodeViewOf(page, *work.Lead, chat, workspaceHref(work.Lead.ID, chat.LeadByCLISession))
		view.Lead = &lead
	}
	for _, sub := range work.Subagents {
		view.Subagents = append(view.Subagents, hubNodeViewOf(page, sub, chat, agentSelectHref(sub.ID)))
	}
	if len(view.Subagents) > graphRowLimit {
		view.GraphClass = "is-fan"
	}
	if work.Hidden > 0 {
		view.Hidden = page.T("overview.hub.more", work.Hidden)
	}
	for _, step := range work.Steps {
		view.Steps = append(view.Steps, hubStepViewOf(page, step, now))
	}
	return view
}

func hubNodeViewOf(page web.Page, node application.GraphNode, chat ChatPanelResult, href string) hubNodeView {
	kind := node.Activity.Kind
	if chat.WaitingCLI[node.ID] {
		kind = activityWait
	}
	view := hubNodeView{
		Key:    "node-" + node.ID,
		Href:   href,
		Role:   typeLabel(page, node.Type),
		Model:  agentModelLabel(page, node.Model, node.Family),
		State:  page.T(keyStatusFinished),
		Class:  "is-finished",
		Family: familyClass(node.Family),
	}
	if !node.Running {
		return view
	}
	view.State = page.T(keyActivityPrefix + kind)
	switch kind {
	case application.ActivityReplied:
		view.Class = "is-replied"
	case activityWait:
		view.Class = "is-waiting"
	default:
		view.Class = "is-working"
	}
	return view
}

func hubStepViewOf(page web.Page, step application.Step, now time.Time) hubStepView {
	view := hubStepView{Running: step.Running, Role: typeLabel(page, step.Type)}
	if !step.Running {
		view.Text = feedText(page, application.FeedEntry{Kind: step.Kind, Text: step.Text})
		view.Time = feedTime(page, step.At, now)
		return view
	}
	view.Text = joinNonEmpty(dotSeparator, page.T(keyActivityPrefix+step.Activity), step.Text)
	view.Since = sinceMillis(step.At)
	view.Time = page.Dur(now.Sub(step.At))
	return view
}

func hubTabs(page web.Page, works []application.Work, index int) *hubTabsView {
	count := len(works)
	if count < 2 {
		return nil
	}
	href := func(at int) string {
		return "/?" + queryWork + "=" + url.QueryEscape(works[(at+count)%count].Key)
	}
	return &hubTabsView{
		PrevHref: href(index - 1),
		NextHref: href(index + 1),
		Position: page.T("overview.hub.position", index+1, count),
	}
}

func hubLinks(page web.Page, waiting int, waitingHref string) []hubLinkView {
	var links []hubLinkView
	if waiting > 0 {
		links = append(links, hubLinkView{Label: page.T("overview.hub.approvals", waiting), Href: waitingHref, Strong: true})
	}
	return append(links,
		hubLinkView{Label: page.T("overview.hub.logs"), Href: workspacePath},
		hubLinkView{Label: page.T("nav.history"), Href: historyPath},
		hubLinkView{Label: page.T("nav.usage"), Href: usagePath},
	)
}

func hubStatus(page web.Page, ov application.Overview, mood string, now time.Time) hubStatusView {
	view := hubStatusView{Watching: watchedLabel(page, ov.Watched), Mood: mood, Latest: page.T("overview.hub.status.none")}
	if entry := ov.Latest; entry != nil {
		view.Latest = feedText(page, *entry)
		view.LatestAt = joinNonEmpty(dotSeparator, typeLabel(page, entry.Type), feedTime(page, entry.At, now))
	}
	return view
}

func watchedLabel(page web.Page, projects []string) string {
	if len(projects) == 0 {
		return page.T("overview.hub.status.nothing")
	}
	shown := projects[:min(len(projects), maxWatchedNames)]
	label := strings.Join(shown, ", ")
	if extra := len(projects) - len(shown); extra > 0 {
		label += " " + page.T("overview.hub.more", extra)
	}
	return label
}

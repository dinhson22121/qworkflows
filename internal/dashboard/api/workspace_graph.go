package api

import (
	"unicode/utf8"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	graphMaxNameRunes  = 20
	graphMaxModelRunes = 22
	graphMaxStateRunes = 24
	graphNameBaseline  = 18.0
	graphModelBaseline = 32.0
	graphMetaBaseline  = 45.0
	graphStateBaseline = 57.0
	graphTagChar       = 6.4
	graphTagPadding    = 12.0
	graphTagHeight     = 16.0
	graphTagMargin     = 4.0
	graphTextCentre    = 4.0
)

type workspaceGraphView struct {
	Empty           bool
	Width           string
	Height          string
	Root            graphRectView
	RootLabel       string
	RootTextY       string
	Paths           []string
	Leads           []graphLeadView
	Tags            []graphTagView
	HiddenLeads     string
	HiddenSubagents string
	HasHidden       bool
}

type graphRectView struct {
	X, Y, W, H string
	CX, CY     string
}

type graphLeadView struct {
	graphNodeView
	Subagents []graphNodeView
}

type graphNodeView struct {
	ID     string
	Tone   string
	Family string
	Search string
	Href   string
	Title  string
	Name   string
	Model  string
	Meta   string
	State  string
	Class  string
	Rect   graphRectView
	NameY  string
	ModelY string
	MetaY  string
	StateY string
}

type graphTagView struct {
	Text  string
	RectX string
	RectY string
	RectW string
	H     string
	X     string
	Y     string
}

func workspaceGraphViews(page web.Page, graph application.Graph, chat ChatPanelResult) workspaceGraphView {
	shapes := make([]graphLeadShape, 0, len(graph.Leads))
	for _, lead := range graph.Leads {
		shapes = append(shapes, graphLeadShape{Subagents: len(lead.Subagents), Delegating: lead.Delegating})
	}
	layout := layoutGraph(shapes)
	view := workspaceGraphView{
		Empty:     len(graph.Leads) == 0,
		Width:     formatCoord(layout.Width),
		Height:    formatCoord(layout.Height),
		Root:      rectView(layout.Root),
		RootLabel: page.T(wsKeyGraphRoot),
		RootTextY: formatCoord(layout.Root.Y + layout.Root.H/2 + graphTextCentre),
		Paths:     layout.Paths,
	}
	for index, lead := range graph.Leads {
		leadActivity := lead.Activity
		if chat.WaitingCLI[lead.ID] {
			leadActivity.Kind = activityWait
		}
		leadNode := graphNodeFor(page, lead.ID, lead.Type, lead.Model, lead.Family, lead.Tokens, leadActivity, lead.Running, !lead.Running, layout.Leads[index])
		group := graphLeadView{graphNodeView: leadNode}
		for position, child := range lead.Subagents {
			node := graphNodeFor(page, child.ID, child.Type, child.Model, child.Family, child.Tokens, child.Activity, child.Running, false, layout.Children[index][position])
			group.Subagents = append(group.Subagents, node)
		}
		view.Leads = append(view.Leads, group)
	}
	for _, point := range layout.Delegating {
		view.Tags = append(view.Tags, delegatingTag(page.T(wsKeyGraphDelegating), point))
	}
	if graph.HiddenLeads > 0 {
		view.HiddenLeads = page.T(wsKeyGraphHiddenLeads, graph.HiddenLeads)
	}
	if graph.HiddenSubagents > 0 {
		view.HiddenSubagents = page.T(wsKeyGraphHiddenSubs, graph.HiddenSubagents)
	}
	view.HasHidden = graph.HiddenLeads > 0 || graph.HiddenSubagents > 0
	return view
}

func graphNodeFor(page web.Page, id, agentType, model, family string, tokens int64, activity application.Activity, running, idle bool, rect graphRect) graphNodeView {
	name := typeLabel(page, agentType)
	modelLabel := agentModelLabel(page, model, family)
	state, detail, tone := page.T(keyStatusFinished), "", toneReplied
	switch {
	case running:
		state, detail, tone = page.T(keyActivityPrefix+activity.Kind), activity.Detail, activityTone(activity.Kind)
	case idle && activity.Kind == activityWait:
		state, tone = page.T(keyActivityPrefix+activity.Kind), activityTone(activity.Kind)
	case idle:
		state = page.T(wsKeyGraphIdle)
	}
	meta := page.T(wsKeyAgentTokens, page.Compact(tokens))
	top := rect.Y
	return graphNodeView{
		ID:     id,
		Tone:   tone,
		Family: family,
		Search: joinNonEmpty(" ", name, modelLabel, model, agentType, id, state, detail),
		Href:   agentSelectHref(id),
		Title:  name + " · " + modelLabel + " · " + meta,
		Name:   truncateRunes(name, graphMaxNameRunes),
		Model:  truncateRunes(modelLabel, graphMaxModelRunes),
		Meta:   meta,
		State:  truncateRunes(state, graphMaxStateRunes),
		Class:  nodeStateClass(running),
		Rect:   rectView(rect),
		NameY:  formatCoord(top + graphNameBaseline),
		ModelY: formatCoord(top + graphModelBaseline),
		MetaY:  formatCoord(top + graphMetaBaseline),
		StateY: formatCoord(top + graphStateBaseline),
	}
}

func nodeStateClass(running bool) string {
	if running {
		return "is-running"
	}
	return "is-finished"
}

func delegatingTag(text string, point graphPoint) graphTagView {
	width := float64(utf8.RuneCountInString(text))*graphTagChar + graphTagPadding
	centre := columnCentre(point.X, width)
	return graphTagView{
		Text:  text,
		RectX: formatCoord(centre - width/2),
		RectY: formatCoord(point.Y - graphTagHeight/2),
		RectW: formatCoord(width),
		H:     formatCoord(graphTagHeight),
		X:     formatCoord(centre),
		Y:     formatCoord(point.Y + graphTagHeight/4),
	}
}

func columnCentre(x, width float64) float64 {
	low, high := graphTagMargin, graphGutterX-graphTagMargin
	if x > graphGutterX {
		low, high = graphGutterX+graphTagMargin, graphCanvasWidth-graphTagMargin
	}
	return min(max(x, low+width/2), high-width/2)
}

func rectView(rect graphRect) graphRectView {
	return graphRectView{
		X:  formatCoord(rect.X),
		Y:  formatCoord(rect.Y),
		W:  formatCoord(rect.W),
		H:  formatCoord(rect.H),
		CX: formatCoord(rect.X + rect.W/2),
		CY: formatCoord(rect.Y + rect.H/2),
	}
}

func truncateRunes(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRunes-1]) + "…"
}

package api

import (
	"fmt"
	"math"
	"strconv"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	wsKeyRadarOwner   = "ws.radar.owner"
	wsKeyRadarMore    = "ws.radar.more"
	wsKeyRadarLabel   = "ws.radar.label"
	wsKeyRadarLabel3D = "ws.radar.3d_label"
	wsKeyRadarHint    = "ws.radar.move_hint"
	wsKeyRadarHint3D  = "ws.radar.3d_hint"
	radarMoreSuffix   = "-more"
	radarOwnerNode    = "owner"
	radarToneWorking  = "working"
	radarToneWaiting  = "waiting"
	radarToneIdle     = "idle"
	familyGemini      = "gemini"
)

const (
	radarSpokeCount   = 8
	radarGroups       = 4
	radarGlowRadius   = 170.0
	radarSparkLength  = 36.0
	radarOwnerIconY   = -20.0
	radarOwnerTextY   = 19.0
	radarOwnerIconBox = 24.0
	radarDensityLarge = "is-large"
	radarDensityDense = "is-dense"
)

var (
	radarRings       = []float64{72, 130, 190, 250}
	radarClaudeNames = map[string]bool{"opus": true, "sonnet": true, "haiku": true, "fable": true, "mythos": true}
)

type radarView struct {
	Empty    bool
	Canvases []radarCanvasView
}

type radarCanvasView struct {
	Class, Width, Height string
	OwnerX, OwnerY       string
	OwnerR, OwnerTextY   string
	OwnerIconX           string
	OwnerIconY           string
	Owner, Label, Hint   string
	Label3D, Hint3D      string
	Density, Glow        string
	GlowR                string
	Rings                []string
	Spokes               []radarLineView
	Lines                []radarLineView
	Sparks               []radarSparkView
	Markers              []radarMarkerView
	Cards                []radarCardView
}

type radarLineView struct {
	X1, Y1, X2, Y2 string
	Class, Marker  string
	From, To       string
}

type radarSparkView struct {
	X, Y, Group string
	From, To    string
}

type radarMarkerView struct {
	ID, Class string
}

type radarPoint struct{ X, Y float64 }

type radarCardView struct {
	Key, X, Y, W, H string
	Node, Slot      string
	More, Group     string
	Density         string
	Agent           radarAgentView
}

type radarAgentView struct {
	ID, Href               string
	Mark                   string
	Type, Model, Task      string
	State, Tone            string
	Tokens, Tool           string
	Search, Filter, Family string
	Slot                   string
	Selected               bool
}

func newRadarView(page web.Page, graph application.Graph, chat ChatPanelResult, selectedID string) radarView {
	agents := map[string]radarAgentView{}
	leads := make([]domain.RadarLead, 0, len(graph.Leads))
	for _, lead := range graph.Leads {
		activity := lead.Activity
		if chat.WaitingCLI[lead.ID] {
			activity.Kind = activityWait
		}
		leadView := radarAgentFor(page, lead.ID, lead.Type, lead.Model, lead.Family, lead.Tokens, activity, lead.Running, !lead.Running)
		leadView.Task = lead.Task
		leadView.Slot = radarLeadSlot(lead)
		agents[lead.ID] = leadView
		entry := domain.RadarLead{RadarAgent: domain.RadarAgent{ID: lead.ID, FirstSeen: lead.FirstSeen}, Hidden: lead.Hidden}
		for _, child := range lead.Subagents {
			childView := radarAgentFor(page, child.ID, child.Type, child.Model, child.Family, child.Tokens, child.Activity, child.Running, false)
			childView.Task = child.Task
			childView.Slot = radarSubSlot(leadView.Slot, child.Type)
			agents[child.ID] = childView
			entry.Subagents = append(entry.Subagents, domain.RadarAgent{ID: child.ID, FirstSeen: child.FirstSeen})
		}
		leads = append(leads, entry)
	}
	if selected, ok := agents[selectedID]; ok {
		selected.Selected = true
		agents[selectedID] = selected
	}
	return radarView{
		Empty: len(leads) == 0,
		Canvases: []radarCanvasView{
			radarCanvas(page, "radar-wide", domain.LayoutRadar(domain.RadarWide, leads), agents),
			radarCanvas(page, "radar-narrow", domain.LayoutRadar(domain.RadarNarrow, leads), agents),
		},
	}
}

func radarAgentFor(page web.Page, id, agentType, model, family string, tokens int64, activity application.Activity, running, idle bool) radarAgentView {
	view := radarAgentView{
		ID:     id,
		Href:   agentSelectHref(id),
		Type:   typeLabel(page, agentType),
		Model:  agentModelLabel(page, model, family),
		Tokens: page.T(wsKeyAgentTokens, page.Compact(tokens)),
		State:  page.T(keyStatusFinished),
		Tone:   radarToneIdle,
		Mark:   "•",
	}
	view.Family, view.Filter = family, toneReplied
	words := joinNonEmpty(" ", view.Type, view.Model, model, agentType, id)
	view.Search = joinNonEmpty(" ", words, view.State)
	switch {
	case family == familyGemini:
		view.Mark = "G"
	case radarClaudeNames[family]:
		view.Mark = "C"
	}
	if running || (idle && activity.Kind == activityWait) {
		applyRadarActivity(page, &view, words, activity)
		return view
	}
	if idle {
		view.State = page.T(wsKeyGraphIdle)
		view.Search = joinNonEmpty(" ", words, view.State)
	}
	return view
}

func applyRadarActivity(page web.Page, view *radarAgentView, words string, activity application.Activity) {
	view.State = page.T(keyActivityPrefix + activity.Kind)
	view.Filter = activityTone(activity.Kind)
	view.Search = joinNonEmpty(" ", words, view.State, activity.Detail)
	switch activity.Kind {
	case activityWait:
		view.Tone = radarToneWaiting
	case activityDone:
	default:
		view.Tone, view.Tool = radarToneWorking, activity.Detail
	}
}

func radarCanvas(page web.Page, class string, layout domain.RadarLayout, agents map[string]radarAgentView) radarCanvasView {
	canvas := radarCanvasView{
		Class:      class,
		Owner:      page.T(wsKeyRadarOwner),
		Label:      page.T(wsKeyRadarLabel),
		Hint:       page.T(wsKeyRadarHint),
		Label3D:    page.T(wsKeyRadarLabel3D),
		Hint3D:     page.T(wsKeyRadarHint3D),
		Width:      formatCoord(layout.Width),
		Height:     formatCoord(layout.Height),
		OwnerX:     formatCoord(layout.OwnerX),
		OwnerY:     formatCoord(layout.OwnerY),
		OwnerR:     formatCoord(domain.RadarOwnerRadius),
		OwnerTextY: formatCoord(layout.OwnerY + radarOwnerTextY),
		OwnerIconX: formatCoord(layout.OwnerX - radarOwnerIconBox/2),
		OwnerIconY: formatCoord(layout.OwnerY + radarOwnerIconY),
		Density:    radarDensityDense,
		Glow:       class + "-glow",
		GlowR:      formatCoord(radarGlowRadius),
		Markers:    radarMarkers(class),
		Spokes:     radarSpokes(layout),
	}
	if layout.Large {
		canvas.Density = radarDensityLarge
	}
	for _, ring := range radarRings {
		canvas.Rings = append(canvas.Rings, formatCoord(ring))
	}
	leads, groups := map[string]domain.RadarCard{}, map[string]int{}
	for _, card := range layout.Cards {
		if card.LeadID == "" {
			groups[card.ID] = len(leads)
			leads[card.ID] = card
		}
	}
	for _, card := range layout.Cards {
		groupID := card.LeadID
		if groupID == "" {
			groupID = card.ID
		}
		index := groups[groupID]
		radarAddEdge(&canvas, layout, card, leads, agents, index)
		view := radarCardFor(page, class, card, agents)
		view.Group, view.Density = " radar-g"+strconv.Itoa(index), canvas.Density
		canvas.Cards = append(canvas.Cards, view)
	}
	return canvas
}

func radarAddEdge(canvas *radarCanvasView, layout domain.RadarLayout, card domain.RadarCard, leads map[string]domain.RadarCard, agents map[string]radarAgentView, index int) {
	childCentre := radarCentreOf(card)
	half := radarPoint{card.W / 2, card.H / 2}
	ownerCentre := radarPoint{layout.OwnerX, layout.OwnerY}
	towards, start := ownerCentre, radarCircleEdge(ownerCentre, childCentre, domain.RadarOwnerRadius)
	kind, from := " is-owner-line", radarOwnerNode
	if parent, ok := leads[card.LeadID]; ok {
		parentCentre := radarCentreOf(parent)
		towards, kind, from = parentCentre, "", card.LeadID
		start = radarRectEdge(parentCentre, childCentre, radarPoint{parent.W / 2, parent.H / 2})
	}
	end := radarRectEdge(childCentre, towards, half)
	working := card.More == 0 && agents[card.ID].Tone == radarToneWorking
	group := " radar-g" + strconv.Itoa(index)
	class := "radar-line"
	if working {
		class += " is-working"
	}
	class += kind + group
	canvas.Lines = append(canvas.Lines, radarLineView{
		X1: formatCoord(start.X), Y1: formatCoord(start.Y), X2: formatCoord(end.X), Y2: formatCoord(end.Y),
		Class: class, Marker: fmt.Sprintf("%s-arrow%d", canvas.Class, index),
		From: from, To: radarNodeID(card),
	})
	if working && math.Hypot(end.X-start.X, end.Y-start.Y) >= radarSparkLength {
		mid := radarPoint{(start.X + end.X) / 2, (start.Y + end.Y) / 2}
		canvas.Sparks = append(canvas.Sparks, radarSparkView{X: formatCoord(mid.X), Y: formatCoord(mid.Y), Group: group, From: from, To: radarNodeID(card)})
	}
}

func radarCentreOf(card domain.RadarCard) radarPoint {
	return radarPoint{card.X + card.W/2, card.Y + card.H/2}
}

func radarRectEdge(centre, towards radarPoint, half radarPoint) radarPoint {
	dx, dy := towards.X-centre.X, towards.Y-centre.Y
	scale := math.Inf(1)
	if dx != 0 {
		scale = min(scale, half.X/math.Abs(dx))
	}
	if dy != 0 {
		scale = min(scale, half.Y/math.Abs(dy))
	}
	return radarPoint{centre.X + dx*scale, centre.Y + dy*scale}
}

func radarCircleEdge(centre, towards radarPoint, radius float64) radarPoint {
	dx, dy := towards.X-centre.X, towards.Y-centre.Y
	scale := radius / math.Hypot(dx, dy)
	return radarPoint{centre.X + dx*scale, centre.Y + dy*scale}
}

func radarSpokes(layout domain.RadarLayout) []radarLineView {
	outer := radarRings[len(radarRings)-1]
	spokes := make([]radarLineView, 0, radarSpokeCount)
	for index := range radarSpokeCount {
		angle := float64(index) * 2 * math.Pi / radarSpokeCount
		start := radarPoint{layout.OwnerX + domain.RadarOwnerRadius*math.Cos(angle), layout.OwnerY + domain.RadarOwnerRadius*math.Sin(angle)}
		end := radarPoint{layout.OwnerX + outer*math.Cos(angle), layout.OwnerY + outer*math.Sin(angle)}
		spokes = append(spokes, radarLineView{X1: formatCoord(start.X), Y1: formatCoord(start.Y), X2: formatCoord(end.X), Y2: formatCoord(end.Y), Class: "radar-spoke"})
	}
	return spokes
}

func radarMarkers(class string) []radarMarkerView {
	markers := make([]radarMarkerView, 0, radarGroups)
	for index := range radarGroups {
		markers = append(markers, radarMarkerView{
			ID:    fmt.Sprintf("%s-arrow%d", class, index),
			Class: "radar-arrow radar-g" + strconv.Itoa(index),
		})
	}
	return markers
}

func radarCardFor(page web.Page, class string, card domain.RadarCard, agents map[string]radarAgentView) radarCardView {
	view := radarCardView{
		Key:  class + "-" + card.ID,
		Node: radarNodeID(card),
		X:    formatCoord(card.X),
		Y:    formatCoord(card.Y),
		W:    formatCoord(card.W),
		H:    formatCoord(card.H),
	}
	if card.More > 0 {
		view.Key += radarMoreSuffix
		view.More = page.T(wsKeyRadarMore, card.More)
		view.Slot = "more|" + agents[card.LeadID].Slot
		return view
	}
	view.Agent = agents[card.ID]
	view.Slot = view.Agent.Slot
	return view
}

func radarNodeID(card domain.RadarCard) string {
	if card.More > 0 {
		return card.ID + radarMoreSuffix
	}
	return card.ID
}

func radarLeadSlot(lead application.GraphLead) string {
	return "lead|" + firstNonEmpty(lead.Tool, application.SourceClaudeCode) + "|" + lead.Project
}

func radarSubSlot(leadSlot, agentType string) string {
	return "sub|" + leadSlot + "|" + agentType
}

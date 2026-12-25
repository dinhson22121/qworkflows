package api

import (
	"strconv"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	wsKeyRadarOwner  = "ws.radar.owner"
	wsKeyRadarMore   = "ws.radar.more"
	wsKeyRadarLabel  = "ws.radar.label"
	radarToneWorking = "working"
	radarToneWaiting = "waiting"
	radarToneIdle    = "idle"
	familyGemini     = "gemini"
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
	Owner, Label         string
	Rings                []string
	Lines                []radarLineView
	Cards                []radarCardView
}

type radarLineView struct {
	X1, Y1, X2, Y2 string
	Class          string
}

type radarCardView struct {
	Key, X, Y, W, H string
	More, Group     string
	Agent           radarAgentView
}

type radarAgentView struct {
	ID, Href                 string
	Mark, Provider           string
	Type, Model, State, Tone string
	Tokens, Tool             string
	Search, Filter, Family   string
	Selected                 bool
}

func newRadarView(page web.Page, graph application.Graph, chat ChatPanelResult, selectedID string) radarView {
	agents := map[string]radarAgentView{}
	leads := make([]domain.RadarLead, 0, len(graph.Leads))
	for _, lead := range graph.Leads {
		activity := lead.Activity
		if chat.WaitingCLI[lead.ID] {
			activity.Kind = activityWait
		}
		agents[lead.ID] = radarAgentFor(page, lead.ID, lead.Type, lead.Model, lead.Family, lead.Tokens, activity, true)
		entry := domain.RadarLead{RadarAgent: domain.RadarAgent{ID: lead.ID, FirstSeen: lead.FirstSeen}, Hidden: lead.Hidden}
		for _, child := range lead.Subagents {
			agents[child.ID] = radarAgentFor(page, child.ID, child.Type, child.Model, child.Family, child.Tokens, child.Activity, child.Running)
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

func radarAgentFor(page web.Page, id, agentType, model, family string, tokens int64, activity application.Activity, running bool) radarAgentView {
	view := radarAgentView{
		ID:       id,
		Href:     agentSelectHref(id),
		Type:     typeLabel(page, agentType),
		Model:    agentModelLabel(page, model, family),
		Tokens:   page.T(wsKeyAgentTokens, page.Compact(tokens)),
		State:    page.T(keyStatusFinished),
		Tone:     radarToneIdle,
		Mark:     "•",
		Provider: "other",
	}
	view.Family, view.Filter = family, toneReplied
	view.Search = joinNonEmpty(" ", view.Type, view.Model, model, agentType, id)
	switch {
	case family == familyGemini:
		view.Mark, view.Provider = "G", familyGemini
	case radarClaudeNames[family]:
		view.Mark, view.Provider = "C", "claude"
	}
	if !running {
		return view
	}
	view.State = page.T(keyActivityPrefix + activity.Kind)
	view.Filter = activityTone(activity.Kind)
	view.Search = joinNonEmpty(" ", view.Search, view.State, activity.Detail)
	switch activity.Kind {
	case activityWait:
		view.Tone = radarToneWaiting
	case activityDone:
	default:
		view.Tone, view.Tool = radarToneWorking, activity.Detail
	}
	return view
}

func radarCanvas(page web.Page, class string, layout domain.RadarLayout, agents map[string]radarAgentView) radarCanvasView {
	canvas := radarCanvasView{
		Class:      class,
		Owner:      page.T(wsKeyRadarOwner),
		Label:      page.T(wsKeyRadarLabel),
		Width:      formatCoord(layout.Width),
		Height:     formatCoord(layout.Height),
		OwnerX:     formatCoord(layout.OwnerX),
		OwnerY:     formatCoord(layout.OwnerY),
		OwnerR:     formatCoord(domain.RadarOwnerRadius),
		OwnerTextY: formatCoord(layout.OwnerY + graphTextCentre),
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
		toX, toY, groupID, kind := layout.OwnerX, layout.OwnerY, card.ID, " is-owner-line"
		if lead, ok := leads[card.LeadID]; ok {
			toX, toY, groupID, kind = lead.X+lead.W/2, lead.Y+lead.H/2, card.LeadID, ""
		}
		group := " radar-g" + strconv.Itoa(groups[groupID])
		line := radarLine(card, toX, toY, agents)
		line.Class += kind + group
		canvas.Lines = append(canvas.Lines, line)
		view := radarCardFor(page, class, card, agents)
		view.Group = group
		canvas.Cards = append(canvas.Cards, view)
	}
	return canvas
}

func radarLine(card domain.RadarCard, toX, toY float64, agents map[string]radarAgentView) radarLineView {
	class := "radar-line"
	if card.More == 0 && agents[card.ID].Tone == radarToneWorking {
		class += " is-working"
	}
	return radarLineView{
		X1:    formatCoord(card.X + card.W/2),
		Y1:    formatCoord(card.Y + card.H/2),
		X2:    formatCoord(toX),
		Y2:    formatCoord(toY),
		Class: class,
	}
}

func radarCardFor(page web.Page, class string, card domain.RadarCard, agents map[string]radarAgentView) radarCardView {
	view := radarCardView{
		Key: class + "-" + card.ID,
		X:   formatCoord(card.X),
		Y:   formatCoord(card.Y),
		W:   formatCoord(card.W),
		H:   formatCoord(card.H),
	}
	if card.More > 0 {
		view.Key += "-more"
		view.More = page.T(wsKeyRadarMore, card.More)
		return view
	}
	view.Agent = agents[card.ID]
	return view
}

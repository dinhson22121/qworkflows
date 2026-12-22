package api

import (
	"fmt"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

type roomView struct {
	Name       string
	Types      string
	Count      string
	Empty      bool
	EmptyLabel string
	Agents     []agentCardView
}

type agentCardView struct {
	Initial     string
	FamilyClass string
	Who         string
	Task        string
	Meta        string
	MetaTitle   string
	Href        string
	LinkText    string
}

func roomViews(page web.Page, rooms []application.Room) []roomView {
	views := make([]roomView, 0, len(rooms))
	for _, room := range rooms {
		views = append(views, roomView{
			Name:       teamLabel(page, room.Team),
			Types:      translated(page, fmt.Sprintf(keyRoomTypesFormat, room.Team)),
			Count:      page.Count(room.Count, keyCountAgentOne, keyCountAgentOther),
			Empty:      len(room.Agents) == 0,
			EmptyLabel: page.T(keyRoomEmpty),
			Agents:     agentCardViews(page, room.Agents),
		})
	}
	return views
}

func agentCardViews(page web.Page, cards []application.AgentCard) []agentCardView {
	views := make([]agentCardView, 0, len(cards))
	for _, card := range cards {
		views = append(views, agentCardOf(page, card))
	}
	return views
}

func agentCardOf(page web.Page, card application.AgentCard) agentCardView {
	href := ""
	if card.ID != "" {
		href = agentHref(card.ID)
	}
	return agentCardView{
		Initial:     initialOf(card.Family),
		FamilyClass: familyClass(card.Family),
		Who:         joinNonEmpty(dotSeparator, modelFamilyLabel(page, card.Model, card.Family), card.Type),
		Task:        card.Task,
		Meta:        page.T(keyAgentMeta, page.Dur(card.Duration), page.Compact(card.Tokens)),
		MetaTitle:   page.Num(card.Tokens),
		Href:        href,
		LinkText:    page.T(keyAgentOpen),
	}
}

package api

import (
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

type roomView struct {
	Name   string
	Detail string
	Count  string
	Agents []agentCardView
}

type agentCardView struct {
	Initial     string
	FamilyClass string
	Who         string
	WhoID       string
	Task        string
	Activity    activityView
	Since       string
	Age         string
	Tokens      string
	TokensTitle string
	Href        string
	LinkText    string
}

func roomViews(page web.Page, rooms []application.Room, now time.Time) []roomView {
	views := make([]roomView, 0, len(rooms))
	for _, room := range rooms {
		views = append(views, roomView{
			Name:   room.Name,
			Detail: joinNonEmpty(dotSeparator, unlessEqual(room.Project, room.Name), unlessEqual(room.Branch, room.Name), sourceLabels(page, room.Sources)),
			Count:  page.Count(len(room.Agents), keyCountAgentOne, keyCountAgentOther),
			Agents: agentCardViews(page, room, now),
		})
	}
	return views
}

func unlessEqual(value, shown string) string {
	if value == shown {
		return ""
	}
	return value
}

func agentCardViews(page web.Page, room application.Room, now time.Time) []agentCardView {
	views := make([]agentCardView, 0, len(room.Agents))
	for _, card := range room.Agents {
		if card.Task == room.Branch || card.Task == room.Project {
			card.Task = ""
		}
		views = append(views, agentCardOf(page, card, now))
	}
	return views
}

func agentCardOf(page web.Page, card application.AgentCard, now time.Time) agentCardView {
	href := ""
	if card.ID != "" {
		href = agentHref(card.ID)
	}
	return agentCardView{
		Initial:     initialOf(card.Family),
		FamilyClass: familyClass(card.Family),
		Who:         joinNonEmpty(dotSeparator, agentModelLabel(page, card.Model, card.Family), typeLabel(page, card.Type)),
		WhoID:       card.Model,
		Task:        card.Task,
		Activity:    activityOf(page, card.Activity, now),
		Since:       sinceMillis(card.Started),
		Age:         page.Dur(card.Duration),
		Tokens:      page.T(keyAgentTokens, page.Compact(card.Tokens)),
		TokensTitle: page.Num(card.Tokens),
		Href:        href,
		LinkText:    page.T(keyAgentOpen),
	}
}

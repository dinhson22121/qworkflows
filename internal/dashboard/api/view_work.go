package api

import (
	"fmt"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	classStatusBase    = "ov-status"
	classStatusRunning = "is-running"
	classStageDone     = "stage-done"
	classStageNow      = "stage-now"
	classStageTodo     = "stage-todo"
	classStageFailed   = "stage-failed"
	classStageSkipped  = "stage-skipped"
	prefixDone         = "✓ "
	prefixNow          = "● "
	prefixFailed       = "✗ "
	dotBaseClass       = "ov-dot"
	segmentBaseClass   = "ov-seg"
	maxVisibleRoles    = 6
)

var stageClasses = map[application.StageState]string{
	application.StageDone:    classStageDone,
	application.StageNow:     classStageNow,
	application.StageFailed:  classStageFailed,
	application.StageSkipped: classStageSkipped,
}

var stagePrefixes = map[application.StageState]string{
	application.StageDone:   prefixDone,
	application.StageNow:    prefixNow,
	application.StageFailed: prefixFailed,
}

type workCardView struct {
	Heading         string
	Title           string
	StatusClass     string
	StatusLabel     string
	Stages          []stageView
	Place           string
	Path            string
	Summary         string
	SummaryTitle    string
	Partial         bool
	Segments        []segmentView
	Roles           []roleView
	ExtraRoles      []roleView
	ExtraRolesLabel string
	DetailsKey      string
}

type stageView struct {
	Class string
	Label string
}

type segmentView struct {
	Bar         string
	Dot         string
	Name        string
	Tokens      string
	TokensTitle string
	Share       string
	Cost        string
}

type roleView struct {
	Dot         string
	Role        string
	Detail      string
	DetailID    string
	Tokens      string
	TokensTitle string
	Cost        string
	Age         string
}

func workCardViews(page web.Page, cards []application.WorkCard) []workCardView {
	views := make([]workCardView, 0, len(cards))
	for _, card := range cards {
		views = append(views, workCardOf(page, card))
	}
	return views
}

func workCardOf(page web.Page, card application.WorkCard) workCardView {
	statusKey := keyStatusFinished
	statusClass := classStatusBase
	if card.Running {
		statusKey = keyStatusRunning
		statusClass = joinNonEmpty(" ", classStatusBase, classStatusRunning)
	}
	projectPart := card.Project
	if projectPart == card.Key || projectPart == card.Title {
		projectPart = ""
	}
	allRoles := roleViews(page, card.Roles)
	visibleRoles := allRoles
	var extraRoles []roleView
	var extraLabel string
	if len(allRoles) > maxVisibleRoles {
		visibleRoles = allRoles[:maxVisibleRoles]
		extraRoles = allRoles[maxVisibleRoles:]
		extraLabel = page.Count(len(extraRoles), keyWorkMoreOne, keyWorkMoreOther)
	}
	return workCardView{
		Heading:         joinNonEmpty(dotSeparator, card.Key, projectPart, sourceLabels(page, card.Sources)),
		Title:           card.Title,
		StatusClass:     statusClass,
		StatusLabel:     page.T(statusKey),
		Stages:          stageViews(page, card.Stages),
		Place:           placeLabel(page, card),
		Path:            joinNonEmpty(atSeparator, card.Path, card.Branch),
		Summary:         page.T(keyWorkSummary, page.Compact(card.Tokens), approxCost(page, card.Tokens, card.Cost), page.Count(card.AgentCount, keyCountAgentOne, keyCountAgentOther), page.Dur(card.Duration)),
		SummaryTitle:    page.Num(card.Tokens),
		Partial:         card.Partial,
		Segments:        segmentViews(page, card.Segments),
		Roles:           visibleRoles,
		ExtraRoles:      extraRoles,
		ExtraRolesLabel: extraLabel,
		DetailsKey:      joinNonEmpty("|", card.Key, card.Project, card.Branch),
	}
}

func stageViews(page web.Page, stages []application.Stage) []stageView {
	views := make([]stageView, 0, len(stages))
	for _, s := range stages {
		views = append(views, stageView{
			Class: stageClass(s.State),
			Label: stagePrefixes[s.State] + page.T(keyStagePrefix+s.Key),
		})
	}
	return views
}

func stageClass(state application.StageState) string {
	if class, ok := stageClasses[state]; ok {
		return class
	}
	return classStageTodo
}

func segmentViews(page web.Page, segments []application.Segment) []segmentView {
	views := make([]segmentView, 0, len(segments))
	for _, s := range segments {
		family := familyClass(s.Family)
		views = append(views, segmentView{
			Bar:         segmentBaseClass + " " + family + " " + pctClass(s.Percent),
			Dot:         dotBaseClass + " " + family,
			Name:        familyLabel(s.Family),
			Tokens:      page.Compact(s.Tokens),
			TokensTitle: page.Num(s.Tokens),
			Share:       fmt.Sprintf("%d%%", s.Percent),
			Cost:        approxCost(page, s.Tokens, s.Cost),
		})
	}
	return views
}

func roleViews(page web.Page, roles []application.Role) []roleView {
	views := make([]roleView, 0, len(roles))
	for _, r := range roles {
		views = append(views, roleView{
			Dot:         dotBaseClass + " " + familyClass(r.Family),
			Role:        roleLabel(page, r),
			Detail:      roleFamilyLabel(page, r),
			DetailID:    r.Model,
			Tokens:      tokensOrNotAvailable(page, r.Tokens),
			TokensTitle: tokensTitle(page, r.Tokens),
			Cost:        costOrEmpty(page, r),
			Age:         page.Dur(r.Duration),
		})
	}
	return views
}

func roleLabel(page web.Page, r application.Role) string {
	if r.IsLead {
		return typeLabel(page, agentsapp.KindLead)
	}
	return typeLabel(page, r.AgentType)
}

func roleFamilyLabel(page web.Page, r application.Role) string {
	if r.Family == "" && r.Model == "" {
		return ""
	}
	return agentModelLabel(page, r.Model, r.Family)
}

func tokensOrNotAvailable(page web.Page, tokens int64) string {
	if tokens == 0 {
		return page.T(keyNotAvailable)
	}
	return page.Compact(tokens)
}

func tokensTitle(page web.Page, tokens int64) string {
	if tokens == 0 {
		return ""
	}
	return page.Num(tokens)
}

func costOrEmpty(page web.Page, r application.Role) string {
	if r.Tokens == 0 {
		return ""
	}
	return approxCost(page, r.Tokens, r.Cost)
}

func placeLabel(page web.Page, card application.WorkCard) string {
	label := page.T("overview.place." + card.Place)
	if card.PRNumber > 0 {
		return joinNonEmpty(dotSeparator, label, page.T("overview.place.pr", card.PRNumber))
	}
	return label
}

package api

import (
	"strings"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

var supportedLanguages = []i18n.Lang{i18n.VI, i18n.EN}

type legendItem struct {
	DotClass string
	Label    string
}

type overviewView struct {
	web.Page
	Ranges           []rangeOption
	Languages        []languageOption
	KPIs             []kpiView
	Legend           []legendItem
	Rooms            []roomView
	ModelsSub        string
	Models           []modelView
	TotalTokens      string
	TotalTokensTitle string
	Work             []workCardView
	Rows             []agentRowView
}

type rangeOption struct {
	ID     string
	Label  string
	Active bool
}

type languageOption struct {
	Code   string
	Label  string
	Active bool
}

func newOverviewView(page web.Page, ov application.Overview, rng application.Range, now time.Time) overviewView {
	return overviewView{
		Page:             page,
		Ranges:           rangeOptions(page, rng),
		Languages:        languageOptions(page),
		KPIs:             kpiViews(page, ov.KPIs, rng),
		Legend:           overviewLegend(ov.Models),
		Rooms:            roomViews(page, ov.Rooms, now),
		ModelsSub:        page.T(modelsSubKey(rng)),
		Models:           modelViews(page, ov.Models),
		TotalTokens:      page.Compact(ov.TotalTokens),
		TotalTokensTitle: page.Num(ov.TotalTokens),
		Work:             workCardViews(page, ov.Work),
		Rows:             agentRowViews(page, ov.Agents, now),
	}
}

func modelsSubKey(rng application.Range) string {
	switch rng {
	case application.RangeToday:
		return keyModelsSubToday
	case application.RangeWeek:
		return keyModelsSubWeek
	default:
		return keyModelsSub
	}
}

func overviewLegend(models []application.ModelUsage) []legendItem {
	items := make([]legendItem, 0, len(models))
	for _, m := range models {
		items = append(items, legendItem{
			DotClass: "ov-dot " + familyClass(m.Family),
			Label:    familyLabel(m.Family),
		})
	}
	return items
}

func rangeOptions(page web.Page, active application.Range) []rangeOption {
	ranges := []struct {
		value application.Range
		key   string
	}{
		{application.RangeLive, keyRangeLive},
		{application.RangeToday, keyRangeToday},
		{application.RangeWeek, keyRangeWeek},
	}
	options := make([]rangeOption, 0, len(ranges))
	for _, r := range ranges {
		options = append(options, rangeOption{
			ID:     string(r.value),
			Label:  page.T(r.key),
			Active: r.value == active,
		})
	}
	return options
}

func languageOptions(page web.Page) []languageOption {
	options := make([]languageOption, 0, len(supportedLanguages))
	for _, lang := range supportedLanguages {
		options = append(options, languageOption{
			Code:   string(lang),
			Label:  strings.ToUpper(string(lang)),
			Active: string(lang) == page.Lang,
		})
	}
	return options
}

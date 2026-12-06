package api

import (
	"strings"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	classStateOK   = "is-ok"
	classStateWarn = "is-warn"
)

var supportedLanguages = []i18n.Lang{i18n.VI, i18n.EN}

type overviewView struct {
	web.Page
	Ranges      []rangeOption
	Languages   []languageOption
	KPIs        []kpiView
	Rooms       []roomView
	Models      []modelView
	TotalTokens string
	QgateState  string
	QgateClass  string
	Work        []workCardView
	Rows        []agentRowView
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

func newOverviewView(page web.Page, ov application.Overview, rng application.Range) overviewView {
	qgateState, qgateClass := qgateStatus(page, ov.QgateConnected)
	return overviewView{
		Page:        page,
		Ranges:      rangeOptions(page, rng),
		Languages:   languageOptions(page),
		KPIs:        kpiViews(page, ov.KPIs),
		Rooms:       roomViews(page, ov.Rooms),
		Models:      modelViews(page, ov.Models),
		TotalTokens: page.Num(ov.TotalTokens),
		QgateState:  qgateState,
		QgateClass:  qgateClass,
		Work:        workCardViews(page, ov.Work),
		Rows:        agentRowViews(page, ov.Agents),
	}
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

func qgateStatus(page web.Page, connected bool) (string, string) {
	if connected {
		return page.T(keySourceReading), classStateOK
	}
	return page.T(keySourceQgateDown), classStateWarn
}

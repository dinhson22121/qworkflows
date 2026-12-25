package api

import (
	"strings"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const maxModelRows = 5

type reportView struct {
	Tiles      []tileView
	Limits     []meterView
	Trend      trendView
	TrendTitle string
	Models     []modelRowView
	ModelsMore string
	Top        string
	DetailHref string
}

type tileView struct {
	Label string
	Value string
	Title string
	Note  string
	Bar   *meterView
}

type meterView struct {
	Label string
	Value string
	Class string
}

type modelRowView struct {
	Name string
	Line string
}

func newReportView(page web.Page, ov application.Overview) reportView {
	view := reportView{
		Tiles:      reportTiles(page, ov),
		Limits:     limitMeters(page, ov.Limits),
		Trend:      newTrendView(page, ov),
		TrendTitle: page.T("overview.v4.trend.daily"),
		DetailHref: usagePath,
	}
	if ov.Days == overviewRanges[rangeToday] {
		view.TrendTitle = page.T("overview.v4.trend.hourly")
	} else {
		view.DetailHref = usageHref(ov.Days, "")
	}
	for _, model := range ov.Models[:min(len(ov.Models), maxModelRows)] {
		view.Models = append(view.Models, modelRowView{
			Name: firstNonEmpty(model.Name, familyLabel("other")),
			Line: page.T("overview.v4.model_line", usageCostOf(page, model.UsageTally).text(page), page.Compact(model.Tokens), model.Percent),
		})
	}
	if extra := len(ov.Models) - maxModelRows; extra > 0 {
		view.ModelsMore = page.T("overview.hub.more", extra)
	}
	top := make([]string, 0, len(ov.Top))
	for _, group := range ov.Top {
		top = append(top, group.Name+": "+usageCostOf(page, group.UsageTally).text(page))
	}
	view.Top = strings.Join(top, " • ")
	return view
}

func reportTiles(page web.Page, ov application.Overview) []tileView {
	name := rangeName(page, ov.Days)
	spend := spendTile(page, page.T("overview.v4.spend", name), usageCostOf(page, ov.Total))
	tokens := tileView{Label: page.T("overview.v4.tokens", name), Value: page.Compact(ov.Total.Tokens), Title: page.Num(ov.Total.Tokens)}
	budget := ov.Budget
	if budget.DailyUSD > 0 {
		spend.Bar = budgetMeter(page, page.Money(budget.DailyUSD), budget.USDPercent())
	}
	if budget.DailyTokens > 0 {
		tokens.Bar = budgetMeter(page, page.Compact(budget.DailyTokens), budget.TokenPercent())
	}
	burn := tileView{Label: page.T("overview.v4.burn"), Value: "–"}
	if ov.BurnPerMinute > 0 {
		burn.Value = page.T("overview.v4.burn_value", page.Compact(ov.BurnPerMinute))
	}
	return []tileView{spend, tokens, burn}
}

func spendTile(page web.Page, label string, cost usageCost) tileView {
	if cost.Unpriced && cost.Money != "" {
		return tileView{Label: label, Value: cost.Money, Note: page.T("overview.v4.plus_unpriced")}
	}
	return tileView{Label: label, Value: cost.text(page)}
}

func budgetMeter(page web.Page, limit string, percent int) *meterView {
	return &meterView{Label: page.T("overview.v4.daily_limit", limit), Value: page.T("overview.v4.percent", percent), Class: pctClass(percent)}
}

func limitMeters(page web.Page, limits application.Limits) []meterView {
	var meters []meterView
	for _, window := range []struct {
		label string
		usage *application.LimitUsage
	}{{page.T("ws.kpi.limit5"), limits.FiveHour}, {page.T("ws.kpi.limit7"), limits.SevenDay}} {
		if window.usage != nil {
			meters = append(meters, meterView{Label: window.label, Value: page.T("overview.v4.percent", window.usage.Percent), Class: pctClass(window.usage.Percent)})
		}
	}
	return meters
}

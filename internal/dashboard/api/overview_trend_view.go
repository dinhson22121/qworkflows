package api

import (
	"fmt"
	"strings"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	trendWidth  = 600.0
	trendHeight = 120.0
	trendInset  = 6.0
)

type trendView struct {
	Empty      string
	TokenAxis  string
	CostAxis   string
	TimeHead   string
	TokenMax   string
	TokenMid   string
	CostMax    string
	TokenPath  string
	CostPath   string
	TokenArea  string
	CostArea   string
	TokenDots  string
	CostDots   string
	Columns    []trendColumn
	Ticks      []string
	TickStart  string
	TickMiddle string
	TickEnd    string
}

type trendColumn struct {
	Key    string
	Label  string
	Tokens string
	Cost   string
	Aria   string
	Side   string
}

func trendLabel(page web.Page, days int, point application.TrendPoint) string {
	if days == overviewRanges[rangeToday] {
		return fmt.Sprintf("%02d:00", point.At.Hour())
	}
	return point.At.Format(page.T(usageDayKey))
}

func newTrendView(page web.Page, ov application.Overview) trendView {
	if ov.Total.Tokens == 0 || len(ov.Trend) == 0 {
		return trendView{Empty: page.T("overview.v4.trend.empty")}
	}
	var maxTokens, maxCost float64
	for _, point := range ov.Trend {
		maxTokens = max(maxTokens, float64(point.Tokens))
		maxCost = max(maxCost, point.Cost)
	}
	view := trendView{
		TokenAxis: page.T("overview.v4.trend.tokens"),
		CostAxis:  page.T("overview.v4.trend.cost"),
		TimeHead:  page.T("overview.v4.trend.time"),
		TokenMax:  page.Compact(int64(maxTokens)),
		TokenMid:  page.Compact(int64(maxTokens / 2)),
		CostMax:   page.Money(maxCost),
	}
	var tokens, cost, tokenDots, costDots strings.Builder
	var firstX, lastX float64
	for i, point := range ov.Trend {
		x := (float64(i) + 0.5) * trendWidth / float64(len(ov.Trend))
		if i == 0 {
			firstX = x
		}
		lastX = x
		plot(&tokens, &tokenDots, i, x, trendY(float64(point.Tokens), maxTokens))
		plot(&cost, &costDots, i, x, trendY(point.Cost, maxCost))
		view.Columns = append(view.Columns, trendColumnOf(page, ov, i, point))
	}
	view.TokenPath, view.CostPath = tokens.String(), cost.String()
	view.TokenArea, view.CostArea = areaPath(view.TokenPath, firstX, lastX), areaPath(view.CostPath, firstX, lastX)
	view.TokenDots, view.CostDots = tokenDots.String(), costDots.String()
	view.Ticks = trendTicks(view.Columns)
	view.TickStart = view.Columns[0].Label
	if last := len(view.Columns) - 1; last > 0 {
		view.TickEnd = view.Columns[last].Label
		if last > 1 {
			view.TickMiddle = view.Columns[last/2].Label
		}
	}
	return view
}

func areaPath(line string, firstX, lastX float64) string {
	if line == "" {
		return ""
	}
	baseY := trendHeight - trendInset
	return fmt.Sprintf("%sL%.1f %.1fL%.1f %.1fZ", line, lastX, baseY, firstX, baseY)
}

func trendTicks(columns []trendColumn) []string {
	n := len(columns)
	if n == 0 {
		return nil
	}
	if n <= 5 {
		ticks := make([]string, n)
		for i, col := range columns {
			ticks[i] = col.Label
		}
		return ticks
	}
	last := n - 1
	indices := []int{0, last / 4, last / 2, (3 * last) / 4, last}
	ticks := make([]string, 0, len(indices))
	for _, idx := range indices {
		ticks = append(ticks, columns[idx].Label)
	}
	return ticks
}

func trendColumnOf(page web.Page, ov application.Overview, i int, point application.TrendPoint) trendColumn {
	column := trendColumn{
		Key:    fmt.Sprintf("trend-%d", i),
		Label:  trendLabel(page, ov.Days, point),
		Tokens: page.Compact(point.Tokens),
		Cost:   page.Money(point.Cost),
		Side:   "is-left",
	}
	if i >= len(ov.Trend)/2 {
		column.Side = "is-right"
	}
	column.Aria = page.T("overview.v4.trend.point", column.Label, column.Tokens, column.Cost)
	return column
}

func trendY(value, biggest float64) float64 {
	if biggest <= 0 {
		return trendHeight - trendInset
	}
	return trendHeight - trendInset - value/biggest*(trendHeight-2*trendInset)
}

func plot(line, dots *strings.Builder, i int, x, y float64) {
	command := "L"
	if i == 0 {
		command = "M"
	}
	fmt.Fprintf(line, "%s%.1f %.1f", command, x, y)
	fmt.Fprintf(dots, "M%.1f %.1fh0", x, y)
}

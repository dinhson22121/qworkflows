package api

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	barGap       = 0.5
	barMinLength = 1.2
)

type modelStackView struct {
	Title     string
	TokenAxis string
	TimeHead  string
	TokenMax  string
	TokenMid  string
	Columns   int
	Legend    []modelKeyView
	Paths     []modelPathView
	Tips      []modelTipView
	Ticks     []string
	Heads     []string
	Rows      []modelTableRow
}

type modelKeyView struct {
	Class  string
	Name   string
	Tokens string
}

type modelPathView struct {
	Class string
	D     string
}

type modelTipView struct {
	Key   string
	Label string
	Side  string
	Aria  string
	Total string
	Lines []modelKeyView
}

type modelTableRow struct {
	Label string
	Total string
	Cells []string
}

func newModelStackView(page web.Page, ov application.Overview, biggest float64, ticks []string) *modelStackView {
	if len(ov.Trend) == 0 || biggest <= 0 {
		return nil
	}
	order, totals, names := modelTotals(ov.Trend)
	view := &modelStackView{
		Title:     page.T("overview.v4.models.title"),
		TokenAxis: page.T("overview.v4.trend.tokens"),
		TimeHead:  page.T("overview.v4.trend.time"),
		TokenMax:  page.Compact(int64(biggest)),
		TokenMid:  page.Compact(int64(biggest / 2)),
		Columns:   len(ov.Trend),
		Paths:     modelPaths(ov.Trend, biggest),
		Ticks:     ticks,
	}
	for _, slot := range order {
		view.Legend = append(view.Legend, modelKeyView{Class: slotClass(slot), Name: modelLabel(page, slot, names[slot]), Tokens: page.Compact(totals[slot])})
		view.Heads = append(view.Heads, modelLabel(page, slot, names[slot]))
	}
	for i, point := range ov.Trend {
		view.Tips = append(view.Tips, modelTipOf(page, ov.Days, i, len(ov.Trend), point, names))
		view.Rows = append(view.Rows, modelRowOf(page, ov.Days, point, order))
	}
	return view
}

func modelTotals(points []application.TrendPoint) ([]int, map[int]int64, map[int]string) {
	totals := map[int]int64{}
	names := map[int]string{}
	for _, point := range points {
		for _, seg := range point.Models {
			totals[seg.Slot] += seg.Tokens
			names[seg.Slot] = seg.Name
		}
	}
	var order []int
	for slot := 1; slot <= application.MaxModelSlots; slot++ {
		if _, present := totals[slot]; present {
			order = append(order, slot)
		}
	}
	if _, present := totals[application.OtherSlot]; present {
		order = append(order, application.OtherSlot)
	}
	return order, totals, names
}

func modelPaths(points []application.TrendPoint, biggest float64) []modelPathView {
	var builders [application.MaxModelSlots + 1]strings.Builder
	for i, point := range points {
		x := columnX(i, len(points))
		var cumulative int64
		for _, seg := range point.Models {
			low := trendY(float64(cumulative), biggest)
			cumulative += seg.Tokens
			high := trendY(float64(cumulative), biggest)
			appendBar(&builders[seg.Slot], x, low, high)
		}
	}
	var paths []modelPathView
	for slot := range builders {
		if builders[slot].Len() > 0 {
			paths = append(paths, modelPathView{Class: slotClass(slot), D: builders[slot].String()})
		}
	}
	return paths
}

func columnX(i, n int) float64 {
	return (float64(i) + 0.5) * trendWidth / float64(n)
}

func appendBar(b *strings.Builder, x, low, high float64) {
	low, high = low-barGap, high+barGap
	if low-high < barMinLength {
		high = low - barMinLength
	}
	fmt.Fprintf(b, "M%.1f %.1fV%.1f", x, low, high)
}

func slotClass(slot int) string {
	if slot == application.OtherSlot {
		return "is-other"
	}
	return fmt.Sprintf("is-m%d", slot)
}

func modelLabel(page web.Page, slot int, name string) string {
	if slot == application.OtherSlot {
		return page.T("overview.v4.models.other")
	}
	return firstNonEmpty(name, familyLabel("other"))
}

func modelTipOf(page web.Page, days, i, n int, point application.TrendPoint, names map[int]string) modelTipView {
	label := trendLabel(page, days, point)
	lines := tipLines(page, point, names)
	parts := make([]string, 0, len(lines))
	for _, line := range lines {
		parts = append(parts, line.Name+": "+line.Tokens)
	}
	side := "is-left"
	if i >= n/2 {
		side = "is-right"
	}
	return modelTipView{
		Key:   fmt.Sprintf("model-%d", i),
		Label: label,
		Side:  side,
		Aria:  modelAria(page, label, point.Tokens, parts),
		Total: page.T("overview.v4.models.total", page.Compact(point.Tokens)),
		Lines: lines,
	}
}

func modelAria(page web.Page, label string, tokens int64, parts []string) string {
	if len(parts) == 0 {
		return page.T("overview.v4.models.none", label, page.Compact(tokens))
	}
	return page.T("overview.v4.models.point", label, page.Compact(tokens), strings.Join(parts, ", "))
}

func tipLines(page web.Page, point application.TrendPoint, names map[int]string) []modelKeyView {
	segments := slices.Clone(point.Models)
	slices.SortFunc(segments, func(a, b application.ModelSegment) int {
		return cmp.Or(cmp.Compare(b.Tokens, a.Tokens), cmp.Compare(a.Slot, b.Slot))
	})
	lines := make([]modelKeyView, 0, len(segments))
	for _, seg := range segments {
		lines = append(lines, modelKeyView{Class: slotClass(seg.Slot), Name: modelLabel(page, seg.Slot, names[seg.Slot]), Tokens: page.Compact(seg.Tokens)})
	}
	return lines
}

func modelRowOf(page web.Page, days int, point application.TrendPoint, order []int) modelTableRow {
	row := modelTableRow{Label: trendLabel(page, days, point), Total: page.Compact(point.Tokens)}
	bySlot := map[int]int64{}
	for _, seg := range point.Models {
		bySlot[seg.Slot] = seg.Tokens
	}
	for _, slot := range order {
		row.Cells = append(row.Cells, page.Compact(bySlot[slot]))
	}
	return row
}

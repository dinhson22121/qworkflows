package api

import (
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

func modelPoint(hour int, models ...application.ModelSegment) application.TrendPoint {
	var tokens int64
	for _, seg := range models {
		tokens += seg.Tokens
	}
	return application.TrendPoint{At: time.Date(2026, 12, 6, hour, 0, 0, 0, time.UTC), Tokens: tokens, Cost: 1, Models: models}
}

func modelOverview(days int, points ...application.TrendPoint) application.Overview {
	return application.Overview{Days: days, Total: application.UsageTally{Tokens: 1}, Trend: points}
}

func TestModelStackIsNilWithoutTokens(t *testing.T) {
	page := testPage(t, i18n.EN)
	if got := newModelStackView(page, modelOverview(1), 0, nil); got != nil {
		t.Fatalf("stack = %+v, want nil for an empty range", got)
	}
}

func TestModelStackLegendFollowsSlotsWithOtherLast(t *testing.T) {
	page := testPage(t, i18n.EN)
	ov := modelOverview(1,
		modelPoint(9, application.ModelSegment{Name: "Opus 5.6", Slot: 2, Tokens: 30}, application.ModelSegment{Slot: application.OtherSlot, Tokens: 4}),
		modelPoint(10, application.ModelSegment{Name: "Sonnet 5.6", Slot: 1, Tokens: 20}, application.ModelSegment{Name: "Opus 5.6", Slot: 2, Tokens: 10}),
	)
	view := newModelStackView(page, ov, 34, []string{"09:00"})
	classes := make([]string, 0, len(view.Legend))
	for _, key := range view.Legend {
		classes = append(classes, key.Class)
	}
	if strings.Join(classes, " ") != "is-m1 is-m2 is-other" {
		t.Fatalf("legend classes = %v", classes)
	}
	if view.Legend[1].Name != "Opus 5.6" || view.Legend[1].Tokens != "40" {
		t.Fatalf("Opus legend = %+v, want its tokens in the range", view.Legend[1])
	}
	if view.Legend[2].Name != "Other" {
		t.Fatalf("Other legend name = %q", view.Legend[2].Name)
	}
}

func TestModelStackHasOnePathPerModelAndStacksFromBaseline(t *testing.T) {
	page := testPage(t, i18n.EN)
	ov := modelOverview(1, modelPoint(9,
		application.ModelSegment{Name: "Sonnet 5.6", Slot: 1, Tokens: 50},
		application.ModelSegment{Name: "Opus 5.6", Slot: 2, Tokens: 50},
	))
	view := newModelStackView(page, ov, 100, []string{"09:00"})
	if len(view.Paths) != 2 || view.Paths[0].Class != "is-m1" || view.Paths[1].Class != "is-m2" {
		t.Fatalf("paths = %+v, want one path per model", view.Paths)
	}
	if !strings.HasPrefix(view.Paths[0].D, "M300.0 113.5V") {
		t.Fatalf("first segment must start at the baseline, got %q", view.Paths[0].D)
	}
}

func TestModelStackTooltipListsLargestFirstAndAllValuesInAria(t *testing.T) {
	page := testPage(t, i18n.EN)
	ov := modelOverview(1, modelPoint(9,
		application.ModelSegment{Name: "Sonnet 5.6", Slot: 1, Tokens: 2000},
		application.ModelSegment{Name: "Opus 5.6", Slot: 2, Tokens: 9000},
		application.ModelSegment{Slot: application.OtherSlot, Tokens: 500},
	))
	tip := newModelStackView(page, ov, 11500, []string{"09:00"}).Tips[0]
	if len(tip.Lines) != 3 || tip.Lines[0].Name != "Opus 5.6" || tip.Lines[2].Name != "Other" {
		t.Fatalf("tooltip lines = %+v, want largest first with Other last", tip.Lines)
	}
	for _, want := range []string{"Opus 5.6: 9.0K", "Sonnet 5.6: 2.0K", "Other: 500"} {
		if !strings.Contains(tip.Aria, want) {
			t.Fatalf("aria = %q, missing %q", tip.Aria, want)
		}
	}
}

func TestModelStackTableHasAColumnPerLegendEntry(t *testing.T) {
	page := testPage(t, i18n.EN)
	ov := modelOverview(7,
		modelPoint(9, application.ModelSegment{Name: "Sonnet 5.6", Slot: 1, Tokens: 2000}),
		modelPoint(10, application.ModelSegment{Name: "Opus 5.6", Slot: 2, Tokens: 900}, application.ModelSegment{Name: "Sonnet 5.6", Slot: 1, Tokens: 100}),
	)
	view := newModelStackView(page, ov, 2000, []string{"09:00", "10:00"})
	if strings.Join(view.Heads, "|") != "Sonnet 5.6|Opus 5.6" {
		t.Fatalf("heads = %v", view.Heads)
	}
	if got := strings.Join(view.Rows[0].Cells, "|"); got != "2.0K|0" {
		t.Fatalf("first row cells = %q, want the model values, zero where absent", got)
	}
	if view.Rows[1].Total != "1.0K" {
		t.Fatalf("second row total = %q", view.Rows[1].Total)
	}
}

func TestOverviewRendersTheModelChartWithoutInlineStyle(t *testing.T) {
	ov := richOverview()
	ov.Days = 7
	ov.Trend = []application.TrendPoint{
		modelPoint(0, application.ModelSegment{Name: "Sonnet 5.6", Slot: 1, Tokens: 700}),
		modelPoint(1, application.ModelSegment{Name: "Sonnet 5.6", Slot: 1, Tokens: 300}, application.ModelSegment{Slot: application.OtherSlot, Tokens: 200}),
	}
	body := overviewPage(t, ov, "/?range=7d", "en")
	mustContain(t, body, "Tokens by model", `class="ov4-seg is-m1"`, `class="ov4-seg is-other"`, `data-columns="2"`, "overview_models.js")
	mustLack(t, body, `style="`)
}

func TestModelStackAriaNamesAnEmptyColumnWithoutTrailingText(t *testing.T) {
	page := testPage(t, i18n.EN)
	ov := modelOverview(7, modelPoint(9), modelPoint(10, application.ModelSegment{Name: "Opus 5.6", Slot: 1, Tokens: 10}))
	tips := newModelStackView(page, ov, 10, []string{"09:00", "10:00"}).Tips
	if !strings.HasSuffix(tips[0].Aria, ": 0 tokens, no model") {
		t.Fatalf("empty column aria = %q", tips[0].Aria)
	}
}

func TestModelStackWithOneModelStillHasLegendAndPath(t *testing.T) {
	page := testPage(t, i18n.EN)
	ov := modelOverview(7, modelPoint(9, application.ModelSegment{Name: "Opus 5.6", Slot: 1, Tokens: 10}))
	view := newModelStackView(page, ov, 10, []string{"09:00"})
	if len(view.Legend) != 1 || len(view.Paths) != 1 {
		t.Fatalf("legend = %d, paths = %d, want 1 each", len(view.Legend), len(view.Paths))
	}
}

func TestTrendHasNoModelStackWhenRangeIsEmpty(t *testing.T) {
	page := testPage(t, i18n.EN)
	if view := newTrendView(page, modelOverview(7)); view.Models != nil || view.Empty == "" {
		t.Fatalf("empty range: models = %v, empty = %q; want no stack and the empty text", view.Models, view.Empty)
	}
}

func TestModelStackKeepsATinySegmentVisible(t *testing.T) {
	page := testPage(t, i18n.EN)
	ov := modelOverview(1, modelPoint(9,
		application.ModelSegment{Name: "Small", Slot: 1, Tokens: 1},
		application.ModelSegment{Name: "Huge", Slot: 2, Tokens: 1_000_000_000},
	))
	view := newModelStackView(page, ov, 1_000_000_001, []string{"09:00"})
	if got := view.Paths[0].D; got != "M300.0 113.5V112.3" {
		t.Fatalf("tiny segment path = %q, want at least 1.2 units of height", got)
	}
}

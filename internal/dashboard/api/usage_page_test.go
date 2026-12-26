package api

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

type fakeUsage struct {
	report application.UsageReport
	got    application.UsageQuery
}

func (f *fakeUsage) Execute(query application.UsageQuery, _ time.Time) application.UsageReport {
	f.got = query
	return f.report
}

func newUsageHandler(t *testing.T, uc UsageUseCase) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	RegisterUsage(mux, UsageDeps{
		Usage:    uc,
		Renderer: mustRenderer(t),
		Bundle:   mustBundle(t),
		Now:      func() time.Time { return testNow },
	})
	return mux
}

func tally(tokens int64, cost float64, unpriced int64) application.UsageTally {
	return application.UsageTally{Tokens: tokens, Cost: cost, Unpriced: unpriced}
}

func usageReport() application.UsageReport {
	dates := domain.LastDays(testNow, 7)
	days := make([]application.UsageDay, len(dates))
	for i, date := range dates {
		days[i] = application.UsageDay{Date: date}
	}
	days[6] = application.UsageDay{UsageTally: tally(123456, 4.5, 23456), Date: dates[6], Percent: 100, IsToday: true, IsChosen: true}
	return application.UsageReport{
		Days:            7,
		AvailableRanges: []int{7, 30},
		Total:           tally(123456, 4.5, 23456),
		Agents:          3,
		AvgTokensPerDay: 17637,
		AvgCostPerDay:   0.64,
		Daily:           days,
		Families:        []application.UsageShare{{UsageTally: tally(123456, 4.5, 23456), Name: "opus", Percent: 100}},
		UnpricedModels:  []string{"claude-new-9"},
		Chosen: application.UsageDayDetail{
			UsageTally: tally(123456, 4.5, 23456),
			Date:       dates[6],
			Agents:     1,
			Models: []application.UsageShare{
				{UsageTally: tally(100000, 4.5, 0), Name: "Opus 5.6", Percent: 81},
				{UsageTally: tally(23456, 0, 23456), Name: "claude-new-9", Percent: 19},
			},
			Runs: []application.UsageRun{
				{UsageTally: tally(100000, 4.0, 0), ID: "group:ticket:QES-9", Ticket: "QES-9", Project: "qgate", Type: "lead", Model: "claude-opus-5-6", Family: "opus"},
				{UsageTally: tally(23456, 0, 23456), ID: "agent-2", Project: "q work", Type: "Explore", Model: "claude-new-9", Family: "other"},
			},
		},
	}
}

func usageBody(t *testing.T, report application.UsageReport, path, lang string) string {
	t.Helper()
	rec := get(t, newUsageHandler(t, &fakeUsage{report: report}), path, map[string]string{"Accept-Language": lang})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, "%!") || strings.Contains(body, " style=") {
		t.Errorf("%s %s: format error or inline style", lang, path)
	}
	return body
}

func expect(t *testing.T, body string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q", want)
		}
	}
}

func TestUsagePageShowsTheStripLedgerAndTheChosenDay(t *testing.T) {
	uc := &fakeUsage{report: usageReport()}
	rec := get(t, newUsageHandler(t, uc), "/usage?days=7&day=2026-12-20", map[string]string{"Accept-Language": "en"})
	if want := (application.UsageQuery{Days: 7, Day: "2026-12-20"}); uc.got != want {
		t.Fatalf("query = %+v", uc.got)
	}
	day := domain.Today(testNow).Format(domain.DayLayout)
	expect(t, rec.Body.String(),
		`class="qw-nav-link" href="/" aria-current="page"`, `href="/usage?days=30"`, `href="/usage?days=7" aria-current="true"`,
		`QW_PRICES: 1 unpriced`, `<li>claude-new-9</li>`,
		`title="123,456"`, `est., without unpriced models`, `>3</strong> agents`, `/ day ($0.64)`,
		`href="/usage?day=`+day+`&amp;days=7"`, `aria-current="date"`, `Today`, `usage-fill pct-100`,
		`Day breakdown`, `$4.50`, `123.5K tokens · 1 agent<`, `Without unpriced models`,
		`Opus 5.6`, `100.0K tokens · $4.50`, `(81% of day)`, `class="usage-unpriced">Unpriced<`,
		`href="/history?day=`+day+`&amp;selected=group%3Aticket%3AQES-9"`, `QES-9`, `Lead Opus 5.6`, `q work`,
		`href="/history?day=`+day+`"`,
		`id="live"`, `/static/live.js`, `/static/usage.js`,
	)
	for _, gone := range []string{"data-companion-card", "export.csv", `type="date"`, "usage-projects-h"} {
		if strings.Contains(rec.Body.String(), gone) {
			t.Errorf("the page still has %q", gone)
		}
	}
}

func TestUsagePageKeepsAChosenDayInTheRangeLinks(t *testing.T) {
	report := usageReport()
	report.Picked = true
	day := report.Chosen.Date.Format(domain.DayLayout)
	expect(t, usageBody(t, report, "/usage?day="+day, "en"), `href="/usage?day=`+day+`&amp;days=30"`)
}

func TestUsagePageEmptyDayNoDataAndLongRange(t *testing.T) {
	report := usageReport()
	report.Chosen = application.UsageDayDetail{Date: report.Daily[0].Date}
	report.UnpricedModels = nil
	empty := application.UsageReport{Days: 7, AvailableRanges: []int{7, 30}, Daily: report.Daily[:6], Chosen: report.Chosen}
	long := usageReport()
	long.Days = 30
	for range 23 {
		long.Daily = append(long.Daily, long.Daily[0])
	}
	for lang, texts := range map[string][2]string{"en": {"No usage on", "No usage recorded"}, "vi": {"không dùng gì", "Chưa có mức sử dụng"}} {
		body := usageBody(t, report, "/usage", lang)
		expect(t, body, texts[0])
		if strings.Contains(body, "usage-chip") || strings.Contains(body, "usage-run ") {
			t.Error("an empty day shows a chip or runs")
		}
		expect(t, usageBody(t, empty, "/usage", lang), texts[0], texts[1])
		expect(t, usageBody(t, long, "/usage?days=30", lang), `<div class="usage-days is-long">`, "#day-")
	}
}

func TestUsageShowsNoAmountPerDayWhenNothingHasAPrice(t *testing.T) {
	report := usageReport()
	report.Total, report.AvgCostPerDay = tally(600000, 0, 600000), 0

	unpriced := usageBody(t, report, "/usage", "en")
	report.Total, report.AvgCostPerDay = tally(600000, 4.5, 1000), 0.64

	if strings.Contains(unpriced, "($0.00)") || !strings.Contains(unpriced, "/ day</li>") {
		t.Error("unpriced range still shows an amount per day")
	}
	expect(t, usageBody(t, report, "/usage", "en"), "/ day ($0.64)")
}

func TestUsageRunKeepsItsProjectOnceWhenTheNameIsTheTask(t *testing.T) {
	report := usageReport()
	report.Chosen.Runs = []application.UsageRun{
		{ID: "a", Task: "Round the totals", Project: "shop", Type: "lead", Model: "claude-opus-5-6", Family: "opus"},
		{ID: "b", Project: "depot", Type: "lead", Model: "claude-opus-5-6", Family: "opus"},
	}

	body := usageBody(t, report, "/usage", "en")

	expect(t, body, "<strong>Round the totals</strong>", "Lead Opus 5.6 · shop<", "<strong>depot</strong>", "Lead Opus 5.6<")
	if strings.Count(body, "depot") != 1 {
		t.Errorf("depot shown %d times", strings.Count(body, "depot"))
	}
}

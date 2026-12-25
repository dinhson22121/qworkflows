package api

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	usageDayKey     = "usage.day_format"
	usageScrollDays = 14
)

type usageRangeOption struct {
	Label  string
	Href   string
	Active bool
}

type usageCost struct {
	Money    string
	Unpriced bool
}

type usageDayRow struct {
	Key         string
	Href        string
	Label       string
	Aria        string
	Tokens      string
	TokensTitle string
	Cost        usageCost
	BarClass    string
	IsToday     bool
	IsChosen    bool
}

type usageShareRow struct {
	Name        string
	Line        string
	Share       string
	Cost        usageCost
	TokensTitle string
	BarClass    string
}

type usageRunRow struct {
	Href        string
	Name        string
	Model       string
	Tokens      string
	TokensTitle string
	Cost        usageCost
}

type usageDetail struct {
	Heading     string
	Cost        usageCost
	Totals      string
	ModelsTitle string
	Models      []usageShareRow
	RunsTitle   string
	Runs        []usageRunRow
	AllHref     string
	AllLabel    string
	Empty       string
}

type usageView struct {
	web.Page
	Ranges           []usageRangeOption
	ChipLabel        string
	UnpricedModels   []string
	TotalTokens      string
	TotalTokensTitle string
	TotalCost        usageCost
	TotalAgents      string
	AgentsUnit       string
	AvgTokens        string
	AvgTokensTitle   string
	PerDay           string
	HasUsage         bool
	LongRange        bool
	Daily            []usageDayRow
	Families         []usageShareRow
	Day              usageDetail
}

func newUsageView(page web.Page, report application.UsageReport) usageView {
	agents := page.Num(int64(report.Agents))
	view := usageView{
		Page:             page,
		Ranges:           usageRangeOptions(page, report),
		UnpricedModels:   report.UnpricedModels,
		TotalTokens:      page.Compact(report.Total.Tokens),
		TotalTokensTitle: page.Num(report.Total.Tokens),
		TotalCost:        usageCostOf(page, report.Total),
		TotalAgents:      agents,
		AgentsUnit:       strings.TrimPrefix(page.Count(report.Agents, keyCountAgentOne, keyCountAgentOther), agents+" "),
		AvgTokens:        page.Compact(report.AvgTokensPerDay),
		AvgTokensTitle:   page.Num(report.AvgTokensPerDay),
		PerDay:           usagePerDay(page, report),
		HasUsage:         report.Total.Tokens > 0,
		LongRange:        len(report.Daily) > usageScrollDays,
		Families:         usageFamilyRows(page, report.Families),
		Day:              usageDetailOf(page, report.Chosen),
	}
	if count := len(report.UnpricedModels); count > 0 {
		view.ChipLabel = page.T("usage.chip", count)
	}
	view.Daily = usageDayRows(page, report, view.LongRange)
	return view
}

func usagePerDay(page web.Page, report application.UsageReport) string {
	if usageCostOf(page, report.Total).Money == "" {
		return page.T("usage.strip.per_day_unpriced")
	}
	return page.T("usage.strip.per_day", page.Money(report.AvgCostPerDay))
}

func usageHref(days int, day string) string {
	values := url.Values{"days": {strconv.Itoa(days)}}
	if day != "" {
		values.Set("day", day)
	}
	return usagePath + "?" + values.Encode()
}

func usageRangeOptions(page web.Page, report application.UsageReport) []usageRangeOption {
	kept := ""
	if report.Picked {
		kept = report.Chosen.Date.Format(domain.DayLayout)
	}
	opts := make([]usageRangeOption, 0, len(report.AvailableRanges))
	for _, days := range report.AvailableRanges {
		opts = append(opts, usageRangeOption{
			Label:  page.T("usage.range.days", days),
			Href:   usageHref(days, kept),
			Active: days == report.Days,
		})
	}
	return opts
}

func usageCostOf(page web.Page, tally application.UsageTally) usageCost {
	cost := usageCost{Money: page.Money(tally.Cost), Unpriced: tally.Unpriced > 0}
	if cost.Unpriced && tally.Cost == 0 {
		cost.Money = ""
	}
	return cost
}

func (c usageCost) text(page web.Page) string {
	switch {
	case !c.Unpriced:
		return c.Money
	case c.Money == "":
		return page.T("usage.unpriced")
	default:
		return page.T("usage.cost.partly", c.Money)
	}
}

func usageDayRows(page web.Page, report application.UsageReport, long bool) []usageDayRow {
	rows := make([]usageDayRow, 0, len(report.Daily))
	for _, d := range report.Daily {
		key := d.Date.Format(domain.DayLayout)
		row := usageDayRow{
			Key:         key,
			Href:        usageHref(report.Days, key),
			Label:       d.Date.Format(page.T(usageDayKey)),
			Tokens:      page.Compact(d.Tokens),
			TokensTitle: page.Num(d.Tokens),
			Cost:        usageCostOf(page, d.UsageTally),
			BarClass:    "usage-fill " + pctClass(d.Percent),
			IsToday:     d.IsToday,
			IsChosen:    d.IsChosen,
		}
		if long {
			row.Href += "#day-" + key
		}
		name := page.Date(d.Date)
		if d.IsToday {
			name += ", " + page.T("usage.ledger.today")
		}
		row.Aria = page.T("usage.ledger.row", name, row.TokensTitle, row.Cost.text(page))
		rows = append(rows, row)
	}
	return rows
}

func usageFamilyRows(page web.Page, families []application.UsageShare) []usageShareRow {
	rows := make([]usageShareRow, 0, len(families))
	for _, f := range families {
		rows = append(rows, usageShareRow{
			Name:        familyLabel(f.Name),
			Line:        page.T("usage.families.line", page.Compact(f.Tokens), f.Percent),
			TokensTitle: page.Num(f.Tokens),
			BarClass:    "usage-fill " + pctClass(f.Percent),
		})
	}
	return rows
}

func usageModelRows(page web.Page, models []application.UsageShare) []usageShareRow {
	rows := make([]usageShareRow, 0, len(models))
	for _, m := range models {
		row := usageShareRow{
			Name:        firstNonEmpty(m.Name, familyLabel("other")),
			Share:       page.T("usage.day.share", m.Percent),
			Cost:        usageCostOf(page, m.UsageTally),
			TokensTitle: page.Num(m.Tokens),
			BarClass:    "usage-fill " + pctClass(max(m.Percent, 1)),
		}
		if row.Cost.Money == "" {
			row.Line = page.T("usage.day.model_unpriced", page.Compact(m.Tokens))
		} else {
			row.Line = page.T("usage.day.model", page.Compact(m.Tokens), row.Cost.Money)
		}
		rows = append(rows, row)
	}
	return rows
}

func usageDetailOf(page web.Page, day application.UsageDayDetail) usageDetail {
	label := day.Date.Format(page.T(usageDayKey))
	detail := usageDetail{Heading: page.T("usage.day.heading", label)}
	if day.Tokens == 0 {
		detail.Empty = page.T("usage.day.empty", label)
		return detail
	}
	key := day.Date.Format(domain.DayLayout)
	detail.Cost = usageCostOf(page, day.UsageTally)
	detail.Totals = page.T("usage.day.totals", page.Compact(day.Tokens), page.Count(day.Agents, keyCountAgentOne, keyCountAgentOther))
	detail.ModelsTitle = page.T("usage.day.models", label)
	detail.Models = usageModelRows(page, day.Models)
	detail.RunsTitle = page.T("usage.day.runs", label)
	detail.Runs = usageRunRows(page, day.Runs, key)
	detail.AllHref = historyDayHref(key, "")
	detail.AllLabel = page.T("usage.day.all", label)
	return detail
}

func historyDayHref(day, selected string) string {
	return historyHref(application.HistoryFilter{Day: day}, selected, 0, nil)
}

func usageRunRows(page web.Page, runs []application.UsageRun, day string) []usageRunRow {
	rows := make([]usageRunRow, 0, len(runs))
	for _, run := range runs {
		name := firstNonEmpty(run.Ticket, run.Task, run.Project)
		model := fmt.Sprintf("%s %s", typeLabel(page, run.Type), agentModelLabel(page, run.Model, run.Family))
		if run.Project != name {
			model = joinNonEmpty(" · ", model, run.Project)
		}
		rows = append(rows, usageRunRow{
			Href:        historyDayHref(day, run.ID),
			Name:        name,
			Model:       model,
			Tokens:      page.Compact(run.Tokens),
			TokensTitle: page.Num(run.Tokens),
			Cost:        usageCostOf(page, run.UsageTally),
		})
	}
	return rows
}

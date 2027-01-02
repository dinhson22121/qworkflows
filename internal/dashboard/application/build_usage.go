package application

import (
	"maps"
	"slices"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

const defaultUsageDays = 7

var allowedUsageRanges = []int{7, 30}

type UsageQuery struct {
	Days int
	Day  string
}

type UsageTally struct {
	Tokens   int64
	Cost     float64
	Unpriced int64
}

func (t *UsageTally) add(more UsageTally) {
	t.Tokens += more.Tokens
	t.Cost += more.Cost
	t.Unpriced += more.Unpriced
}

type UsageDay struct {
	UsageTally
	Date     time.Time
	Percent  int
	IsToday  bool
	IsChosen bool
}

type UsageShare struct {
	UsageTally
	Name    string
	Percent int
}

type UsageReport struct {
	Days            int
	AvailableRanges []int
	Picked          bool
	Total           UsageTally
	Agents          int
	AvgTokensPerDay int64
	AvgCostPerDay   float64
	Daily           []UsageDay
	Families        []UsageShare
	Models          []UsageShare
	UnpricedModels  []string
	Chosen          UsageDayDetail
	history         map[string]ModelHistory
	dailyModels     []map[string]int64
}

type BuildUsage struct {
	Agents      AgentLister
	Prices      domain.PriceList
	HistoryDays int
}

type usageAccum struct {
	report    UsageReport
	dayIndex  map[string]int
	chosenKey string
	families  map[string]UsageTally
	models    map[string]UsageTally
	allModels map[string]UsageTally
	unpriced  map[string]struct{}
}

func (b BuildUsage) Execute(query UsageQuery, now time.Time) UsageReport {
	acc := b.newAccum(query, now)
	all := b.Agents.Execute(now)
	for _, agent := range all {
		b.addAgent(&acc, agent)
	}
	acc.finish()
	acc.report.Chosen.Runs = b.topRuns(all, acc.chosenKey)
	return acc.report
}

func (b BuildUsage) newAccum(query UsageQuery, now time.Time) usageAccum {
	historyDays := b.HistoryDays
	if historyDays <= 0 {
		historyDays = defaultUsageDays
	}
	available := availableUsageRanges(historyDays)
	days := normalizeUsageDays(query.Days, available)
	acc := usageAccum{
		report:    UsageReport{Days: days, AvailableRanges: available, history: map[string]ModelHistory{}},
		dayIndex:  map[string]int{},
		families:  map[string]UsageTally{},
		models:    map[string]UsageTally{},
		allModels: map[string]UsageTally{},
		unpriced:  map[string]struct{}{},
	}
	for i, date := range domain.LastDays(now, days) {
		acc.report.Daily = append(acc.report.Daily, UsageDay{Date: date})
		acc.report.dailyModels = append(acc.report.dailyModels, nil)
		acc.dayIndex[date.Format(domain.DayLayout)] = i
	}
	acc.choose(query.Day)
	return acc
}

func (acc *usageAccum) choose(requested string) {
	today := len(acc.report.Daily) - 1
	chosen, picked := acc.dayIndex[requested]
	if !picked {
		chosen = today
	}
	day := &acc.report.Daily[chosen]
	day.IsChosen = true
	acc.report.Daily[today].IsToday = true
	acc.report.Picked = picked
	acc.report.Chosen.Date = day.Date
	acc.chosenKey = day.Date.Format(domain.DayLayout)
}

func availableUsageRanges(historyDays int) []int {
	ranges := make([]int, 0, len(allowedUsageRanges))
	for _, r := range allowedUsageRanges {
		if r <= historyDays {
			ranges = append(ranges, r)
		}
	}
	if len(ranges) == 0 {
		return []int{historyDays}
	}
	return ranges
}

func normalizeUsageDays(requested int, available []int) int {
	if slices.Contains(available, requested) {
		return requested
	}
	return available[0]
}

func (b BuildUsage) addAgent(acc *usageAccum, agent agentsapp.Summary) {
	var own UsageTally
	onChosen := int64(0)
	for day, byRate := range agent.UsageByDay {
		acc.noteHistory(day, byRate)
		index, inPeriod := acc.dayIndex[day]
		if !inPeriod {
			continue
		}
		for rate, usage := range byRate {
			one := b.tally(rate, usage)
			acc.addRate(rate.Model, one)
			acc.report.Daily[index].add(one)
			acc.report.dailyModels[index] = addModelTokens(acc.report.dailyModels[index], agentsapp.ModelDisplayName(rate.Model), one.Tokens)
			own.add(one)
			addTo(acc.allModels, agentsapp.ModelDisplayName(rate.Model), one)
			if day == acc.chosenKey {
				addTo(acc.models, agentsapp.ModelDisplayName(rate.Model), one)
				onChosen += one.Tokens
			}
		}
	}
	if own.Tokens > 0 {
		acc.report.Agents++
	}
	if onChosen > 0 {
		acc.report.Chosen.Agents++
	}
}

func (acc *usageAccum) noteHistory(day string, byRate map[agentsapp.UsageRate]agentsapp.TokenUsage) {
	for rate, usage := range byRate {
		name := agentsapp.ModelDisplayName(rate.Model)
		if usage.Total() == 0 {
			continue
		}
		entry := acc.report.history[name]
		entry.Tokens += usage.Total()
		if entry.FirstDay == "" || day < entry.FirstDay {
			entry.FirstDay = day
		}
		acc.report.history[name] = entry
	}
}

func (b BuildUsage) tally(rate agentsapp.UsageRate, usage agentsapp.TokenUsage) UsageTally {
	one := UsageTally{Tokens: usage.Total(), Cost: usageCost(rate, usage, b.Prices)}
	if !b.Prices.Has(rate.Model) {
		one.Unpriced = one.Tokens
	}
	return one
}

func (acc *usageAccum) addRate(model string, one UsageTally) {
	if one.Tokens == 0 {
		return
	}
	addTo(acc.families, agentsapp.ModelFamily(model), one)
	if one.Unpriced > 0 && model != "" {
		acc.unpriced[model] = struct{}{}
	}
}

func addTo(totals map[string]UsageTally, name string, one UsageTally) {
	if one.Tokens == 0 {
		return
	}
	sum := totals[name]
	sum.add(one)
	totals[name] = sum
}

func (acc *usageAccum) finish() {
	report := &acc.report
	var biggest int64
	for _, day := range report.Daily {
		report.Total.add(day.UsageTally)
		biggest = max(biggest, day.Tokens)
		if day.IsChosen {
			report.Chosen.UsageTally = day.UsageTally
		}
	}
	for i := range report.Daily {
		report.Daily[i].Percent = barPercent(report.Daily[i].Tokens, biggest)
	}
	report.AvgTokensPerDay = report.Total.Tokens / int64(report.Days)
	report.AvgCostPerDay = report.Total.Cost / float64(report.Days)
	report.Families = familyShares(acc.families)
	report.Chosen.Models = modelShares(acc.models)
	report.Models = modelShares(acc.allModels)
	report.UnpricedModels = slices.Sorted(maps.Keys(acc.unpriced))
}

func barPercent(tokens, biggest int64) int {
	if tokens <= 0 {
		return 0
	}
	return max(domain.Percent(tokens, biggest), 1)
}

package application

import (
	"cmp"
	"slices"
	"strings"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

const maxSpendGroups = 3

func (b BuildUsage) hourlyTrend(all []agentsapp.Summary, now time.Time, slots map[string]int) []TrendPoint {
	points := make([]TrendPoint, now.Hour()+1)
	byHour := make([]map[string]int64, len(points))
	for hour := range points {
		points[hour].At = time.Date(now.Year(), now.Month(), now.Day(), hour, 0, 0, 0, now.Location())
	}
	for _, agent := range all {
		for hour, byRate := range agent.UsageByHour {
			if hour >= len(points) {
				continue
			}
			one := b.tallyRates(byRate)
			points[hour].Tokens += one.Tokens
			points[hour].Cost += one.Cost
			for rate, usage := range byRate {
				byHour[hour] = addModelTokens(byHour[hour], agentsapp.ModelDisplayName(rate.Model), usage.Total())
			}
		}
	}
	for hour := range points {
		points[hour].Models = stackSegments(byHour[hour], slots)
	}
	return points
}

func (b BuildUsage) tallyRates(byRate map[agentsapp.UsageRate]agentsapp.TokenUsage) UsageTally {
	var sum UsageTally
	for rate, usage := range byRate {
		sum.add(b.tally(rate, usage))
	}
	return sum
}

func (b BuildUsage) topSpenders(all []agentsapp.Summary, dates []time.Time) []SpendGroup {
	totals := map[string]UsageTally{}
	for _, bucket := range groupHistoryAgents(all) {
		for _, date := range dates {
			run, used := b.runOn(bucket, date.Format(domain.DayLayout))
			if !used {
				continue
			}
			if name := cmp.Or(run.Ticket, run.Project); name != "" {
				addTo(totals, name, run.UsageTally)
			}
		}
	}
	groups := make([]SpendGroup, 0, len(totals))
	for name, tally := range totals {
		groups = append(groups, SpendGroup{Name: name, UsageTally: tally})
	}
	slices.SortFunc(groups, func(a, b SpendGroup) int {
		return cmp.Or(compareUsage(a.UsageTally, b.UsageTally), strings.Compare(a.Name, b.Name))
	})
	return groups[:min(len(groups), maxSpendGroups)]
}

func burnPerMinute(all []agentsapp.Summary) int64 {
	var recent int64
	for _, agent := range all {
		recent += agent.RecentTokens
	}
	return recent / int64(agentsapp.RecentWindow/time.Minute)
}

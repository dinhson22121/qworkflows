package application

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

const maxUsageRuns = 3

type UsageDayDetail struct {
	UsageTally
	Date   time.Time
	Agents int
	Models []UsageShare
	Runs   []UsageRun
}

type UsageRun struct {
	UsageTally
	ID      string
	Ticket  string
	Project string
	Task    string
	Type    string
	Model   string
	Family  string
}

func compareUsage(a, b UsageTally) int {
	return cmp.Or(cmp.Compare(b.Cost, a.Cost), cmp.Compare(b.Tokens, a.Tokens))
}

func familyShares(totals map[string]UsageTally) []UsageShare {
	var shares []UsageShare
	for _, family := range familyOrder {
		if tally, used := totals[family]; used {
			shares = append(shares, UsageShare{UsageTally: tally, Name: family})
		}
	}
	return withPercents(shares)
}

func modelShares(totals map[string]UsageTally) []UsageShare {
	shares := make([]UsageShare, 0, len(totals))
	for _, name := range slices.Sorted(maps.Keys(totals)) {
		shares = append(shares, UsageShare{UsageTally: totals[name], Name: name})
	}
	slices.SortStableFunc(shares, func(a, b UsageShare) int { return compareUsage(a.UsageTally, b.UsageTally) })
	return withPercents(shares)
}

func withPercents(shares []UsageShare) []UsageShare {
	parts := make([]int64, len(shares))
	for i, share := range shares {
		parts[i] = share.Tokens
	}
	for i, percent := range domain.LargestRemainderPercents(parts) {
		shares[i].Percent = percent
	}
	return shares
}

func (b BuildUsage) topRuns(all []agentsapp.Summary, day string) []UsageRun {
	var runs []UsageRun
	for _, bucket := range groupHistoryAgents(all) {
		if run, used := b.runOn(bucket, day); used {
			runs = append(runs, run)
		}
	}
	slices.SortFunc(runs, func(a, b UsageRun) int {
		return cmp.Or(compareUsage(a.UsageTally, b.UsageTally), strings.Compare(a.ID, b.ID))
	})
	return runs[:min(len(runs), maxUsageRuns)]
}

func (b BuildUsage) runOn(bucket historyBucket, day string) (UsageRun, bool) {
	var tally UsageTally
	var active []agentsapp.Summary
	for _, agent := range bucket.agents {
		before := tally.Tokens
		for rate, usage := range agent.UsageByDay[day] {
			tally.add(b.tally(rate, usage))
		}
		if tally.Tokens > before {
			active = append(active, agent)
		}
	}
	if len(active) == 0 {
		return UsageRun{}, false
	}
	slices.SortStableFunc(active, compareGroupMembers)
	primary := active[0]
	id := bucket.agents[0].ID
	if len(bucket.agents) > 1 {
		id = historyGroupPrefix + bucket.key
	}
	projects := distinctSorted(active, func(a agentsapp.Summary) string { return a.Project })
	return UsageRun{
		UsageTally: tally,
		ID:         id,
		Ticket:     bucket.ticket,
		Project:    strings.Join(projects, historyProjectSeparator),
		Task:       agentTask(primary),
		Type:       agentType(primary),
		Model:      primary.Model,
		Family:     primary.ModelFamily,
	}, true
}

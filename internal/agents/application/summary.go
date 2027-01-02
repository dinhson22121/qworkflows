package application

import (
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

type Summary struct {
	ID            string
	ParentID      string
	Kind          string
	Sandbox       string
	Tool          string
	Epoch         int
	Project       string
	Branch        string
	Cwd           string
	AgentType     string
	Description   string
	Title         string
	Model         string
	ModelFamily   string
	Activity      Activity
	Status        string
	Open          bool
	FirstSeen     time.Time
	LastActivity  time.Time
	LastFailureAt time.Time
	Duration      time.Duration
	Tokens        domain.TokenUsage
	Usage         map[domain.UsageRate]domain.TokenUsage
	UsageToday    map[domain.UsageRate]domain.TokenUsage
	UsageWeek     map[domain.UsageRate]domain.TokenUsage
	UsageByDay    map[string]map[domain.UsageRate]domain.TokenUsage
	UsageByHour   map[int]map[domain.UsageRate]domain.TokenUsage
	RecentTokens  int64
	Partial       bool
}

type Activity struct {
	Kind   string
	Detail string
	Since  time.Time
}

func activityOf(a *domain.Agent) Activity {
	current := a.Activity()
	return Activity{Kind: string(current.Kind), Detail: current.Detail, Since: current.Since}
}

const (
	weekWindow   = 7 * 24 * time.Hour
	RecentWindow = 15 * time.Minute

	FinishedSubagentLinger = 30 * time.Second
)

func Summarize(a *domain.Agent, now time.Time) Summary {
	summary := Summary{
		ID:            a.ID,
		ParentID:      a.ParentID,
		Kind:          string(a.Kind),
		Sandbox:       a.Sandbox,
		Tool:          a.Tool,
		Epoch:         a.Epoch,
		Project:       a.Project,
		Branch:        a.Branch,
		Cwd:           a.Cwd,
		AgentType:     a.AgentType,
		Description:   a.Description,
		Title:         a.Title(),
		Model:         a.Model,
		ModelFamily:   domain.ModelFamily(a.Model),
		Activity:      activityOf(a),
		Status:        string(a.Status(now)),
		FirstSeen:     a.FirstSeen,
		LastActivity:  a.LastActivity,
		LastFailureAt: a.LastFailureAt,
		Duration:      a.Duration(now),
		Tokens:        a.TotalTokens(),
		Usage:         a.UsageByRate(),
		UsageToday:    a.UsageByRateSince(startOfDay(now)),
		UsageWeek:     a.UsageByRateSince(now.Add(-weekWindow)),
		UsageByDay:    a.UsageByLocalDay(now.Location()),
		Partial:       a.IsPartial(),
	}
	if today := startOfDay(now); !a.LastActivity.Before(today) {
		summary.UsageByHour = a.UsageByHourSince(today)
	}
	if since := now.Add(-RecentWindow); !a.LastActivity.Before(since) {
		summary.RecentTokens = totalTokens(a.UsageByRateSince(since))
	}
	return summary
}

func SummarizeOpen(a *domain.Agent, now time.Time, open map[string]bool) Summary {
	summary := Summarize(a, now)
	summary.Open = isOpenLead(a, open)
	return summary
}

func isOpenLead(a *domain.Agent, open map[string]bool) bool {
	return a.Kind == domain.KindLead && a.Sandbox == "" && open[a.ID]
}

func openSessionsOf(port OpenSessions) map[string]bool {
	if port == nil {
		return nil
	}
	return port.Open()
}

func totalTokens(byRate map[domain.UsageRate]domain.TokenUsage) int64 {
	var sum domain.TokenUsage
	for _, usage := range byRate {
		sum = sum.Add(usage)
	}
	return sum.Total()
}

func nowFrom(clock func() time.Time) time.Time {
	if clock == nil {
		return time.Now()
	}
	return clock()
}

func snapshotOf(a *domain.Agent, clock func() time.Time) Summary {
	return Summarize(a, nowFrom(clock))
}

func startOfDay(now time.Time) time.Time {
	year, month, day := now.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, now.Location())
}

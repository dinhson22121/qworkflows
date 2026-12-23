package application

import (
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

type Summary struct {
	ID           string
	ParentID     string
	Kind         string
	Sandbox      string
	Epoch        int
	Project      string
	Branch       string
	Cwd          string
	AgentType    string
	Description  string
	Model        string
	ModelFamily  string
	Team         string
	Status       string
	FirstSeen    time.Time
	LastActivity time.Time
	Duration     time.Duration
	Tokens       domain.TokenUsage
	Usage        map[domain.UsageRate]domain.TokenUsage
	UsageToday   map[domain.UsageRate]domain.TokenUsage
	UsageWeek    map[domain.UsageRate]domain.TokenUsage
	UsageByDay   map[string]map[domain.UsageRate]domain.TokenUsage
	Partial      bool
}

const weekWindow = 7 * 24 * time.Hour

func Summarize(a *domain.Agent, resolver domain.TeamResolver, now time.Time) Summary {
	return Summary{
		ID:           a.ID,
		ParentID:     a.ParentID,
		Kind:         string(a.Kind),
		Sandbox:      a.Sandbox,
		Epoch:        a.Epoch,
		Project:      a.Project,
		Branch:       a.Branch,
		Cwd:          a.Cwd,
		AgentType:    a.AgentType,
		Description:  a.Description,
		Model:        a.Model,
		ModelFamily:  domain.ModelFamily(a.Model),
		Team:         a.Team(resolver),
		Status:       string(a.Status(now)),
		FirstSeen:    a.FirstSeen,
		LastActivity: a.LastActivity,
		Duration:     a.Duration(now),
		Tokens:       a.TotalTokens(),
		Usage:        a.UsageByRate(),
		UsageToday:   a.UsageByRateSince(startOfDay(now)),
		UsageWeek:    a.UsageByRateSince(now.Add(-weekWindow)),
		UsageByDay:   a.UsageByLocalDay(now.Location()),
		Partial:      a.IsPartial(),
	}
}

func nowFrom(clock func() time.Time) time.Time {
	if clock == nil {
		return time.Now()
	}
	return clock()
}

func snapshotOf(a *domain.Agent, resolver domain.TeamResolver, clock func() time.Time) Summary {
	return Summarize(a, resolver, nowFrom(clock))
}

func startOfDay(now time.Time) time.Time {
	year, month, day := now.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, now.Location())
}

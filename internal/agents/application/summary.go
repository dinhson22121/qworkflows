package application

import (
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

type Summary struct {
	ID             string
	ParentID       string
	Kind           string
	Sandbox        string
	Epoch          int
	Project        string
	Branch         string
	Cwd            string
	AgentType      string
	Description    string
	Model          string
	ModelFamily    string
	Team           string
	Status         string
	FirstSeen      time.Time
	LastActivity   time.Time
	Duration       time.Duration
	Tokens         domain.TokenUsage
	TokensByFamily map[string]domain.TokenUsage
	TodayByFamily  map[string]domain.TokenUsage
	Partial        bool
}

func Summarize(a *domain.Agent, resolver domain.TeamResolver, now time.Time) Summary {
	return Summary{
		ID:             a.ID,
		ParentID:       a.ParentID,
		Kind:           string(a.Kind),
		Sandbox:        a.Sandbox,
		Epoch:          a.Epoch,
		Project:        a.Project,
		Branch:         a.Branch,
		Cwd:            a.Cwd,
		AgentType:      a.AgentType,
		Description:    a.Description,
		Model:          a.Model,
		ModelFamily:    domain.ModelFamily(a.Model),
		Team:           a.Team(resolver),
		Status:         string(a.Status(now)),
		FirstSeen:      a.FirstSeen,
		LastActivity:   a.LastActivity,
		Duration:       a.Duration(now),
		Tokens:         a.TotalTokens(),
		TokensByFamily: tokensByFamily(a.Tokens),
		TodayByFamily:  tokensByFamily(a.TokensSince(startOfDay(now))),
		Partial:        a.IsPartial(),
	}
}

func snapshotOf(a *domain.Agent, resolver domain.TeamResolver, clock func() time.Time) Summary {
	if clock == nil {
		clock = time.Now
	}
	return Summarize(a, resolver, clock())
}

func tokensByFamily(byModel map[string]domain.TokenUsage) map[string]domain.TokenUsage {
	grouped := make(map[string]domain.TokenUsage, len(byModel))
	for model, usage := range byModel {
		family := domain.ModelFamily(model)
		grouped[family] = grouped[family].Add(usage)
	}
	return grouped
}

func startOfDay(now time.Time) time.Time {
	year, month, day := now.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, now.Location())
}

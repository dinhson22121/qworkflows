package application

import (
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

const weekWindow = weekWindowDays * 24 * time.Hour

func agentsInRange(all, running []agentsapp.Summary, rng Range, now time.Time) []agentsapp.Summary {
	switch rng {
	case RangeToday:
		return activeSince(all, domain.StartOfDay(now))
	case RangeWeek:
		return activeSince(all, now.Add(-weekWindow))
	default:
		return running
	}
}

func activeSince(agents []agentsapp.Summary, cutoff time.Time) []agentsapp.Summary {
	filtered := make([]agentsapp.Summary, 0, len(agents))
	for _, agent := range agents {
		if !agent.LastActivity.Before(cutoff) {
			filtered = append(filtered, agent)
		}
	}
	return filtered
}

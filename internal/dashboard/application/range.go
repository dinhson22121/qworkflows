package application

import (
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

func agentsInRange(all, running []agentsapp.Summary, rng Range, _ time.Time) []agentsapp.Summary {
	switch rng {
	case RangeToday:
		return usageToday(all)
	case RangeWeek:
		return usageWeek(all)
	default:
		return running
	}
}

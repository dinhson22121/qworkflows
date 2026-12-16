package domain

import (
	"iter"
	"time"
)

func (a *Agent) UsageByRate() map[UsageRate]TokenUsage {
	return a.usageByRate(func(messageUsage) bool { return true })
}

func (a *Agent) UsageByRateSince(start time.Time) map[UsageRate]TokenUsage {
	return a.usageByRate(func(item messageUsage) bool {
		return !item.At.IsZero() && !item.At.Before(start)
	})
}

func (a *Agent) usageByRate(include func(messageUsage) bool) map[UsageRate]TokenUsage {
	totals := map[UsageRate]TokenUsage{}
	for item := range a.recordedUsage() {
		if include(item) {
			rate := item.rate()
			totals[rate] = totals[rate].Add(item.Usage)
		}
	}
	return totals
}

func (a *Agent) recordedUsage() iter.Seq[messageUsage] {
	return func(yield func(messageUsage) bool) {
		for _, item := range a.usageByMessage {
			if !yield(item) {
				return
			}
		}
		for _, item := range a.unkeyedUsage {
			if !yield(item) {
				return
			}
		}
	}
}

func (m messageUsage) rate() UsageRate {
	return UsageRate{Model: m.Model, Fast: m.Fast, LongPrompt: m.Usage.PromptTokens() > LongPromptTokens}
}

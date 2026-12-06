package domain

import "time"

func (a *Agent) TokensSince(start time.Time) map[string]TokenUsage {
	totals := map[string]TokenUsage{}
	add := func(item messageUsage) {
		if !item.At.Before(start) && !item.At.IsZero() {
			totals[item.Model] = totals[item.Model].Add(item.Usage)
		}
	}
	for _, item := range a.usageByMessage {
		add(item)
	}
	for _, item := range a.unkeyedUsage {
		add(item)
	}
	return totals
}

package domain

import "time"

func (a *Agent) UsageByHourSince(start time.Time) map[int]map[UsageRate]TokenUsage {
	var hours map[int]map[UsageRate]TokenUsage
	for item := range a.recordedUsage() {
		if item.At.IsZero() || item.At.Before(start) {
			continue
		}
		hour := item.At.In(start.Location()).Hour()
		if hours == nil {
			hours = map[int]map[UsageRate]TokenUsage{}
		}
		if hours[hour] == nil {
			hours[hour] = map[UsageRate]TokenUsage{}
		}
		rate := item.rate()
		hours[hour][rate] = hours[hour][rate].Add(item.Usage)
	}
	return hours
}

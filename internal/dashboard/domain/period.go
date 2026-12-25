package domain

import "time"

const (
	DayLayout = "2006-01-02"

	noon = 12
)

func calendarDay(year int, month time.Month, day int, loc *time.Location) time.Time {
	return time.Date(year, month, day, noon, 0, 0, 0, loc)
}

func Today(now time.Time) time.Time {
	year, month, day := now.Date()
	return calendarDay(year, month, day, now.Location())
}

func LastDays(now time.Time, days int) []time.Time {
	today := Today(now)
	dates := make([]time.Time, days)
	for i := range dates {
		dates[i] = today.AddDate(0, 0, i+1-days)
	}
	return dates
}

func ValidDay(raw string) string {
	if _, err := time.Parse(DayLayout, raw); err != nil {
		return ""
	}
	return raw
}

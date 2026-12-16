package domain

import "time"

type LimitWindow struct {
	UsedPercent float64
	ResetsAt    time.Time
}

type UsageLimits struct {
	FiveHour *LimitWindow
	SevenDay *LimitWindow
}

func (l UsageLimits) IsEmpty() bool {
	return l.FiveHour == nil && l.SevenDay == nil
}

func (l UsageLimits) UpdatedWith(newer UsageLimits) UsageLimits {
	if newer.FiveHour != nil {
		l.FiveHour = newer.FiveHour
	}
	if newer.SevenDay != nil {
		l.SevenDay = newer.SevenDay
	}
	return l
}

// Current leaves out the windows that were reset after the numbers were saved.
func (l UsageLimits) Current(now time.Time) UsageLimits {
	return UsageLimits{FiveHour: l.FiveHour.current(now), SevenDay: l.SevenDay.current(now)}
}

func (w *LimitWindow) current(now time.Time) *LimitWindow {
	if w == nil || !now.Before(w.ResetsAt) {
		return nil
	}
	return w
}

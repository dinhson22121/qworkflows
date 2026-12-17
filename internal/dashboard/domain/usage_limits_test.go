package domain

import (
	"testing"
	"time"
)

var limitsNow = time.Date(2026, time.December, 16, 12, 0, 0, 0, time.UTC)

func TestUpdatedWithKeepsWindowsThatAreNotInTheNewNumbers(t *testing.T) {
	oldFive, oldSeven := &LimitWindow{UsedPercent: 1}, &LimitWindow{UsedPercent: 2}
	newFive := &LimitWindow{UsedPercent: 3}
	saved := UsageLimits{FiveHour: oldFive, SevenDay: oldSeven}

	got := saved.UpdatedWith(UsageLimits{FiveHour: newFive})

	if got.FiveHour != newFive || got.SevenDay != oldSeven || saved.FiveHour != oldFive {
		t.Errorf("UpdatedWith() = %+v, saved = %+v", got, saved)
	}
}

func TestCurrentHidesWindowsThatWereReset(t *testing.T) {
	limits := UsageLimits{
		FiveHour: &LimitWindow{ResetsAt: limitsNow},
		SevenDay: &LimitWindow{ResetsAt: limitsNow.Add(time.Second)},
	}

	got := limits.Current(limitsNow)

	if got.FiveHour != nil || got.SevenDay == nil {
		t.Errorf("Current() = %+v, want only the 7-day window", got)
	}
	if !limits.Current(limitsNow.Add(time.Hour)).IsEmpty() || !(UsageLimits{}).Current(limitsNow).IsEmpty() {
		t.Error("IsEmpty() = false, want no current window")
	}
}

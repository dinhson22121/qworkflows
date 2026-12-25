package domain

import (
	"testing"
	"time"
)

func TestLastDaysCountsEveryLocalDayAcrossClockChanges(t *testing.T) {
	for _, tc := range []struct{ zone, now, first string }{
		{"America/New_York", "2026-03-10", "2026-03-04"},
		{"America/Santiago", "2026-09-09", "2026-09-03"},
		{"Europe/London", "2026-10-28", "2026-10-22"},
	} {
		loc, err := time.LoadLocation(tc.zone)
		if err != nil {
			t.Fatal(err)
		}
		now, err := time.ParseInLocation(DayLayout+" 15:04", tc.now+" 00:30", loc)
		if err != nil {
			t.Fatal(err)
		}
		seen := map[string]bool{}
		dates := LastDays(now, 7)
		for _, date := range dates {
			seen[date.Format(DayLayout)] = true
		}
		if len(seen) != 7 || dates[0].Format(DayLayout) != tc.first || dates[6].Format(DayLayout) != tc.now {
			t.Errorf("%s: %v", tc.zone, dates)
		}
	}
}

func TestValidDayKeepsOnlyRealCalendarDays(t *testing.T) {
	for raw, want := range map[string]string{"2026-12-25": "2026-12-25", "2026-02-30": "", "today": "", "": ""} {
		if got := ValidDay(raw); got != want {
			t.Errorf("%q = %q, want %q", raw, got, want)
		}
	}
}

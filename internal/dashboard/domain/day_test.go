package domain_test

import (
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

func TestStartOfDayReturnsLocalMidnight(t *testing.T) {
	location := time.FixedZone("UTC+7", 7*60*60)
	now := time.Date(2026, time.December, 6, 15, 30, 45, 123, location)

	got := domain.StartOfDay(now)

	want := time.Date(2026, time.December, 6, 0, 0, 0, 0, location)
	if !got.Equal(want) {
		t.Errorf("StartOfDay() = %v, want %v", got, want)
	}
	if got.Location() != location {
		t.Errorf("StartOfDay() location = %v, want %v", got.Location(), location)
	}
}

func TestStartOfDayOfMidnightIsItself(t *testing.T) {
	now := time.Date(2026, time.December, 6, 0, 0, 0, 0, time.UTC)

	if got := domain.StartOfDay(now); !got.Equal(now) {
		t.Errorf("StartOfDay(midnight) = %v, want %v", got, now)
	}
}

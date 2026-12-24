package api

import "testing"

func TestStatusLineWindowKeepsResetsWithinYear9999Only(t *testing.T) {
	used := 10.0
	latest := 253402300799.0
	tooLate := 300000000000.0

	accepted := (&statusLineWindow{UsedPercentage: &used, ResetsAt: &latest}).toDomain()
	if accepted == nil || accepted.ResetsAt.Year() != 9999 {
		t.Fatalf("latest reset = %+v, want a window in year 9999", accepted)
	}
	if got := (&statusLineWindow{UsedPercentage: &used, ResetsAt: &tooLate}).toDomain(); got != nil {
		t.Fatalf("reset beyond year 9999 = %+v, want none", got)
	}
}

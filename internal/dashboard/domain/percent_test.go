package domain_test

import (
	"testing"

	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

func TestPercentRoundsToNearestWholeNumber(t *testing.T) {
	tests := []struct {
		name  string
		part  int64
		total int64
		want  int
	}{
		{name: "exact half rounds up", part: 1, total: 8, want: 13},
		{name: "one third rounds down", part: 1, total: 3, want: 33},
		{name: "two thirds rounds up", part: 2, total: 3, want: 67},
		{name: "whole total", part: 40, total: 40, want: 100},
		{name: "zero part", part: 0, total: 40, want: 0},
		{name: "zero total returns zero", part: 5, total: 0, want: 0},
		{name: "negative total returns zero", part: 5, total: -1, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := domain.Percent(tt.part, tt.total); got != tt.want {
				t.Errorf("Percent(%d, %d) = %d, want %d", tt.part, tt.total, got, tt.want)
			}
		})
	}
}

func TestLargestRemainderPercentsSumsToHundred(t *testing.T) {
	tests := []struct {
		name  string
		parts []int64
		want  []int
	}{
		{name: "empty", parts: nil, want: []int{}},
		{name: "all zeros", parts: []int64{0, 0}, want: []int{0, 0}},
		{name: "single item", parts: []int64{42}, want: []int{100}},
		{name: "three equal", parts: []int64{1, 1, 1}, want: []int{34, 33, 33}},
		{name: "two dominant and tiny", parts: []int64{4400000, 340100, 500}, want: []int{93, 7, 0}},
		{name: "tie breaks by larger value then index", parts: []int64{1, 1, 2}, want: []int{25, 25, 50}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := domain.LargestRemainderPercents(tt.parts)
			if len(got) != len(tt.want) {
				t.Fatalf("len = %d, want %d", len(got), len(tt.want))
			}
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Errorf("idx %d = %d, want %d (full=%v)", i, got[i], tt.want[i], got)
				}
			}
		})
	}
}

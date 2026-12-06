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

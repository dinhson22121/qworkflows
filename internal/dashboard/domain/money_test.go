package domain_test

import (
	"testing"

	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

func TestCostUSDScalesTokensByPricePerMillion(t *testing.T) {
	tests := []struct {
		name   string
		tokens int64
		price  float64
		want   float64
	}{
		{name: "one million tokens at a flat price", tokens: 1_000_000, price: 15, want: 15},
		{name: "fractional result", tokens: 500_000, price: 3, want: 1.5},
		{name: "zero tokens cost nothing", tokens: 0, price: 15, want: 0},
		{name: "unknown family price is zero", tokens: 2_000_000, price: 0, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := domain.CostUSD(tt.tokens, tt.price); got != tt.want {
				t.Errorf("CostUSD(%d, %v) = %v, want %v", tt.tokens, tt.price, got, tt.want)
			}
		})
	}
}

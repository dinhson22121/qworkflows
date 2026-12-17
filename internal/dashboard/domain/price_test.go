package domain_test

import (
	"math"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

const (
	million       = 1_000_000
	costTolerance = 1e-9
)

func TestCostUSDUsesTheRateOfEachTokenType(t *testing.T) {
	prices := domain.APIListPrices()
	tests := []struct {
		name       string
		model      string
		tokens     domain.BillableTokens
		longPrompt bool
		fast       bool
		want       float64
	}{
		{name: "input", model: "claude-opus-5-5", tokens: domain.BillableTokens{Input: million}, want: 4},
		{name: "output", model: "claude-opus-5-5", tokens: domain.BillableTokens{Output: million}, want: 20},
		{name: "cache read", model: "claude-opus-5-5", tokens: domain.BillableTokens{CacheRead: million}, want: 0.2},
		{name: "five minute cache write", model: "claude-opus-5-5", tokens: domain.BillableTokens{CacheWrite5m: million}, want: 5},
		{name: "one hour cache write", model: "claude-opus-5-5", tokens: domain.BillableTokens{CacheWrite1h: million}, want: 8},
		{name: "fast mode doubles the cost", model: "claude-opus-5-5", tokens: domain.BillableTokens{Output: million}, fast: true, want: 40},
		{name: "older model of the same family", model: "claude-opus-4-8", tokens: domain.BillableTokens{Input: million}, want: 5},
		{name: "haiku short prompt", model: "claude-haiku-5-5", tokens: domain.BillableTokens{Input: million}, want: 0.1},
		{name: "haiku long prompt", model: "claude-haiku-5-5", tokens: domain.BillableTokens{Input: million}, longPrompt: true, want: 0.5},
		{name: "long prompt without a second rate", model: "claude-sonnet-5-5", tokens: domain.BillableTokens{Input: million}, longPrompt: true, want: 2},
		{name: "dated model id", model: "claude-haiku-4-5-20251001", tokens: domain.BillableTokens{Input: million}, want: 1},
		{name: "unknown model is free", model: "gpt-like", tokens: domain.BillableTokens{Input: million}, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := prices.Find(tt.model).CostUSD(tt.tokens, tt.longPrompt, tt.fast)

			if math.Abs(got-tt.want) > costTolerance {
				t.Errorf("CostUSD() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestEmptyPriceListAcceptsOverrides(t *testing.T) {
	var empty domain.PriceList

	got := empty.With(map[string]domain.Price{"my-model": {Input: 7}})

	if got.Find("my-model").Standard.Input != 7 {
		t.Errorf("Find() = %+v", got.Find("my-model"))
	}
}

func TestPriceListWithOverridesLeavesTheListUnchanged(t *testing.T) {
	list := domain.APIListPrices()

	merged := list.With(map[string]domain.Price{"claude-opus-5-5": {Input: 1}, "my-model": {Input: 7}})

	if merged.Find("claude-opus-5-5").Standard.Input != 1 || merged.Find("My-Model").Standard.Input != 7 {
		t.Errorf("overrides not applied: %+v", merged)
	}
	if list.Find("claude-opus-5-5").Standard.Input != 4 {
		t.Error("With() changed the original list")
	}
}

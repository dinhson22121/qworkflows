package domain_test

import (
	"testing"

	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

func TestPriceListReadsTheBaseModelBehindItsSuffixes(t *testing.T) {
	prices := domain.APIListPrices()
	tests := map[string]string{
		"claude-sonnet-5-5[1m]":               "claude-sonnet-5-5",
		"claude-opus-5-6-max[1m]":             "claude-opus-5-6",
		"claude-opus-4-6-20260101[1m]":        "claude-opus-4-6",
		"claude-sonnet-4-6-high":              "claude-sonnet-4-6",
		"claude-sonnet-4-6-low":               "claude-sonnet-4-6",
		"claude-opus-5-6-medium":              "claude-opus-5-6",
		"claude-opus-5-6[1m]-xhigh":           "claude-opus-5-6",
		"Claude-Haiku-4-5-20251001-HIGH[1M]":  "claude-haiku-4-5",
		"claude-opus-4-5-20251101":            "claude-opus-4-5",
		"claude-opus-4-1-20250805-high[200k]": "claude-opus-4-1",
	}
	for model, base := range tests {
		if !prices.Has(model) || prices.Find(model) != prices.Find(base) {
			t.Errorf("%q: Has = %v, price %+v, want that of %q", model, prices.Has(model), prices.Find(model), base)
		}
	}
}

func TestPriceListNeverGuessesAnUnknownModel(t *testing.T) {
	prices := domain.APIListPrices()
	for _, model := range []string{"claude-sonnet-9[1m]", "claude-sonnet-9-max", "claude-opus-5-6-preview", "claude-opus-5-6[1m]-preview", "gpt-5-max", "[1m]", ""} {
		if prices.Has(model) || prices.Find(model) != (domain.ModelPrice{}) {
			t.Errorf("%q got a price %+v", model, prices.Find(model))
		}
	}
}

func TestPriceListPrefersAnExactConfiguredName(t *testing.T) {
	prices := domain.APIListPrices().With(map[string]domain.Price{
		"claude-sonnet-5-5[1m]": {Input: 7},
		"Some-Model-Max":        {Input: 9},
		"claude-opus-5-6":       {Input: 3},
	})
	tests := map[string]float64{
		"claude-sonnet-5-5[1m]":   7,
		"claude-sonnet-5-5":       2,
		"claude-sonnet-5-5-high":  2,
		"some-model-max":          9,
		"claude-opus-5-6-max[1m]": 3,
	}
	for model, input := range tests {
		if got := prices.Find(model).Standard.Input; got != input {
			t.Errorf("%q input = %v, want %v", model, got, input)
		}
	}
	if prices.Has("some-model") {
		t.Error("a configured name with a suffix must not price the bare name")
	}
}

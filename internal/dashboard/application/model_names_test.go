package application

import (
	"testing"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

func TestPriceListAndAgentNamesAgreeOnSuffixes(t *testing.T) {
	prices := domain.APIListPrices()
	const base = "claude-opus-5-6"
	for _, suffix := range []string{"[1m]", "-low", "-medium", "-high", "-xhigh", "-max", "-20260101", "-max[1m]", "[1m]-high", "-20260101-high[1m]"} {
		model := base + suffix
		if got := agentsapp.ModelDisplayName(model); got != agentsapp.ModelDisplayName(base) {
			t.Errorf("agents name of %q = %q", model, got)
		}
		if !prices.Has(model) {
			t.Errorf("no price for %q", model)
		}
	}
}

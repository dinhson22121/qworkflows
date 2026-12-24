package api

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
)

type fakeUsage struct {
	report  application.UsageReport
	gotDays int
}

func (f *fakeUsage) Execute(requestedDays int, _ time.Time) application.UsageReport {
	f.gotDays = requestedDays
	return f.report
}

func newUsageHandler(t *testing.T, uc UsageUseCase) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	RegisterUsage(mux, UsageDeps{
		Usage:    uc,
		Renderer: mustRenderer(t),
		Bundle:   mustBundle(t),
		Now:      func() time.Time { return testNow },
	})
	return mux
}

func TestUsagePageRendersTotalsDailyBarsTablesAndEstimateNote(t *testing.T) {
	uc := &fakeUsage{report: application.UsageReport{
		Days:            30,
		AvailableRanges: []int{7, 30},
		TotalTokens:     123456,
		TotalCost:       4.5,
		TotalAgents:     3,
		AvgTokensPerDay: 4115,
		AvgCostPerDay:   0.15,
		Daily: []application.UsageDay{
			{Date: testNow, Tokens: 123456, Cost: 4.5, Percent: 100},
		},
		Models: []application.ModelUsage{
			{Family: "opus", Tokens: 123456, Agents: 3, Percent: 100, Cost: 4.5},
		},
		Projects: []application.UsageProject{
			{Name: "qworkflows", Agents: 2, Tokens: 100000, Cost: 4.0},
			{IsOther: true, Agents: 1, Tokens: 23456, Cost: 0.5},
		},
		TopAgents: []application.UsageAgent{
			{ID: "agent-1", Type: "lead", Family: "opus", Model: "claude-opus-4-6", Project: "qworkflows", Tokens: 100000, Cost: 4.0},
		},
	}}

	rec := get(t, newUsageHandler(t, uc), "/usage?days=30", map[string]string{"Accept-Language": "en"})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if uc.gotDays != 30 {
		t.Fatalf("gotDays = %d, want 30", uc.gotDays)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`href="/usage" aria-current="page"`,
		`Costs are estimates at API list prices.`,
		`href="/usage?days=7"`,
		`href="/usage?days=30"`,
		`123.5K`,
		`title="123,456"`,
		`$4.50`,
		`pct-100`,
		`qworkflows`,
		`href="/agents/agent-1"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q", want)
		}
	}
	if strings.Contains(body, " style=") {
		t.Error("inline style rendered on usage page")
	}
}

func TestUsagePageWarnsAboutModelsWithoutAPrice(t *testing.T) {
	uc := &fakeUsage{report: application.UsageReport{Days: 7, AvailableRanges: []int{7}, UnpricedModels: []string{"claude-new-9"}}}
	rec := get(t, newUsageHandler(t, uc), "/usage", map[string]string{"Accept-Language": "en"})
	if !strings.Contains(rec.Body.String(), "No list price for claude-new-9") {
		t.Error("the page does not name the model without a price")
	}
}

func TestUsagePageHasNoFormatErrorsInEitherLanguage(t *testing.T) {
	report := application.UsageReport{
		Days:            30,
		AvailableRanges: []int{7, 30},
		TotalTokens:     875700,
		TotalAgents:     4,
		Models: []application.ModelUsage{
			{Family: "opus", Tokens: 875700, Agents: 4, Percent: 100, Cost: 4.5},
		},
	}
	for _, lang := range []string{"vi", "en"} {
		for _, tc := range []struct {
			name   string
			report application.UsageReport
		}{{name: "with data", report: report}, {name: "empty", report: application.UsageReport{Days: 30, AvailableRanges: []int{7, 30}}}} {
			uc := &fakeUsage{report: tc.report}
			rec := get(t, newUsageHandler(t, uc), "/usage?days=30", map[string]string{"Accept-Language": lang})
			if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "%!") {
				t.Errorf("%s %s: status %d, body contains a format error: %v", lang, tc.name, rec.Code, strings.Contains(rec.Body.String(), "%!"))
			}
		}
	}
}

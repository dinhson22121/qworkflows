package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
)

func TestOverviewRendersV2SectionsAndEscapesXSS(t *testing.T) {
	fake := &fakeOverview{overview: richOverview()}
	leads := fakeWaitingLeads{{LeadID: "lead-9", CLISessionID: "agent-1"}}
	rec := get(t, newTestHandlerWithLeads(t, fake, leads), "/", map[string]string{"Accept-Language": "en"})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, xssPayload) {
		t.Error("unescaped XSS payload found in overview HTML")
	}
	for _, want := range []string{
		`href="/static/overview_v2.css"`,
		`href="/static/companion3d.css"`,
		`src="/static/companion3d.js"`,
		`src="/static/companion.js"`,
		`href="/workspace"`,
		`href="/chat?lead=lead-9"`,
		`href="/usage"`,
		`href="/chat?agent=agent-1"`,
		`href="/history?project=linhtinh"`,
		"~/.claude/projects",
		"Not found",
		"box-1",
		"data-companion-card",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("overview body missing %q", want)
		}
	}
}

func TestOverviewAllPricedOmitsWarningDot(t *testing.T) {
	ov := application.Overview{}
	rec := get(t, newTestHandler(t, &fakeOverview{overview: ov}), "/", map[string]string{"Accept-Language": "en"})
	body := rec.Body.String()

	if strings.Contains(body, "ov-warn-dot") {
		t.Error("warning dot must not render when all models have a price")
	}
	if !strings.Contains(body, "All priced") || !strings.Contains(body, "Nothing is running") {
		t.Error("empty overview missing expected idle / all-priced text")
	}
}

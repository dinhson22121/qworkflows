package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

func overviewPage(t *testing.T, overview application.Overview, target, lang string, leads ...WaitingLead) string {
	t.Helper()
	rec := get(t, newTestHandlerWithLeads(t, &fakeOverview{overview: overview}, fakeWaitingLeads(leads)), target, map[string]string{"Accept-Language": lang})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	return rec.Body.String()
}

func mustContain(t *testing.T, body string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q", want)
		}
	}
}

func mustLack(t *testing.T, body string, unwanted ...string) {
	t.Helper()
	for _, not := range unwanted {
		if strings.Contains(body, not) {
			t.Errorf("body must not contain %q", not)
		}
	}
}

func TestOverviewShowsAgentsReportAndCompanion(t *testing.T) {
	body := overviewPage(t, richOverview(), "/", "en")

	mustContain(t, body,
		"Agents working (1)", "Lead · Opus 5.6", "Running tests", "744.5M tokens", "$1248.00", "go test ./...",
		`href="/workspace?agent=lead-1"`, "&#43;2 in Workspace", "Finished", "Unpriced",
		"$1482.50", "811.2M", "24.2K tok/min", "QES-163", `href="/usage"`,
		`href="/?range=7d"`, `href="/?range=30d"`, "<svg", "<table", "data-companion-card", `id="budget-dialog"`,
		`action="/budget"`, "~/.claude/projects", "Not found",
	)
	mustLack(t, body, xssPayload, "data-message-box", "data-talk", "lead_message.js", "companion_talk.js", "chat.js",
		"stale detail", `style="`, "progress")
}

func TestOverviewBubbleIsBuiltFromRealFigures(t *testing.T) {
	ov := richOverview()
	ov.Budget = application.BudgetStatus{Budget: domain.Budget{DailyUSD: 2000}, Level: domain.BudgetSafe, Spent: 1482.5}

	body := overviewPage(t, ov, "/", "en")

	mustContain(t, body, "Today: 811.2M tokens, $1482.50.", "1 agent at work on QES-163.", "Budget: within the limit.")
}

func TestOverviewSpendTileKeepsUnpricedOnItsOwnLine(t *testing.T) {
	ov := richOverview()
	ov.Total = overviewTally(100, 1.5, 40)

	body := overviewPage(t, ov, "/", "en")

	mustContain(t, body, ">$1.50</strong>", `<span class="ov4-tile-label">&#43; unpriced</span>`)
}

func TestOverviewAsksForTheRangeInTheAddress(t *testing.T) {
	for target, days := range map[string]int{"/": 1, "/?range=today": 1, "/?range=7d": 7, "/?range=30d": 30, "/?range=nonsense": 1} {
		fake := &fakeOverview{overview: richOverview()}
		get(t, newTestHandler(t, fake), target, nil)
		if fake.query.Days != days {
			t.Errorf("%s asked for %d days, want %d", target, fake.query.Days, days)
		}
	}
}

func TestOverviewBudgetBarsOnlyWithABudget(t *testing.T) {
	ov := richOverview()
	without := overviewPage(t, ov, "/", "en")
	mustContain(t, without, "Not set", "<dd>0 today</dd>", "<dd>–</dd>", `class="ov4-insight-grid"`, `class="ws-live"`, `data-ov-look`, `class="ov4-wrench"`, `class="ov4-area is-tokens"`, `class="ov4-area is-cost"`, `class="ov4-yaxis"`)
	mustLack(t, without, "ov4-budget-bar")

	ov.Budget = application.BudgetStatus{Budget: domain.Budget{DailyUSD: 2000, DailyTokens: 1_000_000_000}, Level: domain.BudgetWarn, Spent: 1700, Tokens: 100}
	with := overviewPage(t, ov, "/", "en")
	mustContain(t, with, "pct-85", "$2000.00", "$300.00", "Reached 80%", "<dd>1 today</dd>", `value="2000"`, `value="1000"`, "never stops an agent")

	ov.Budget.Level, ov.Budget.Spent = domain.BudgetOver, 2200
	over := overviewPage(t, ov, "/", "en")
	mustContain(t, over, "pct-100", "110%", "Over the daily budget", "<dd>2 today</dd>")
}

func TestOverviewShowsTheAccountLimitsWhenKnown(t *testing.T) {
	ov := richOverview()
	mustLack(t, overviewPage(t, ov, "/", "en"), "5-hour limit")
	ov.Limits = application.Limits{FiveHour: &application.LimitUsage{Percent: 42}, SevenDay: &application.LimitUsage{Percent: 7}}
	mustContain(t, overviewPage(t, ov, "/", "en"), "5-hour limit", "7-day limit", "pct-42", "pct-7")
}

func TestOverviewWhenNothingRuns(t *testing.T) {
	ov := application.Overview{Days: 1, Ranges: []int{1, 7}}

	body := overviewPage(t, ov, "/", "en")

	mustContain(t, body, "Agents working (0)", "No agent has worked in the last hour", "–", "Nobody is working right now.", "No usage recorded")
}

func TestOverviewMarksAWaitingLead(t *testing.T) {
	ov := richOverview()
	ov.Working[0].ID = "cli-1"

	body := overviewPage(t, ov, "/", "en", WaitingLead{LeadID: "lead-9", CLISessionID: "cli-1"})

	mustContain(t, body, `href="/workspace?lead=lead-9"`, "Waiting for you", "1 lead is waiting for you.")
}

func TestOverviewSpeaksVietnamese(t *testing.T) {
	body := overviewPage(t, richOverview(), "/?range=7d", "vi")
	mustContain(t, body, "Agent đang làm", "Ngân sách &amp; cảnh báo")
}

func postBudget(t *testing.T, set *fakeSetBudget, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	handler := newOverviewMux(t, Deps{Overview: &fakeOverview{}, Budget: set})
	req := httptest.NewRequest(http.MethodPost, "/budget", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestPostBudgetSavesAndReturnsToTheSameRange(t *testing.T) {
	set := &fakeSetBudget{}
	rec := postBudget(t, set, url.Values{"usd": {"25.5"}, "tokens_millions": {"1.5"}, "range": {"7d"}})

	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/?budget=saved&range=7d" {
		t.Fatalf("status %d location %q", rec.Code, rec.Header().Get("Location"))
	}
	if set.usd != 25.5 || set.tokens != 1_500_000 {
		t.Errorf("saved %v %v", set.usd, set.tokens)
	}
	postBudget(t, set, url.Values{"usd": {""}, "tokens_millions": {""}})
	if set.usd != 0 || set.tokens != 0 {
		t.Errorf("empty fields must clear the budget, got %v %v", set.usd, set.tokens)
	}
}

func TestPostBudgetRefusesWhatIsNoNumber(t *testing.T) {
	for _, form := range []url.Values{{"usd": {"abc"}}, {"tokens_millions": {"1e999"}}, {"tokens_millions": {"NaN"}}, {"tokens_millions": {"-1"}}, {"tokens_millions": {"0.0000004"}}, {"tokens_millions": {"1e-22"}}} {
		set := &fakeSetBudget{}
		rec := postBudget(t, set, form)
		if rec.Header().Get("Location") != "/?budget=invalid" || set.calls != 0 {
			t.Errorf("%v: location %q calls %d", form, rec.Header().Get("Location"), set.calls)
		}
	}
	if rec := postBudget(t, &fakeSetBudget{err: domain.ErrInvalidBudget}, url.Values{"usd": {"-3"}}); rec.Header().Get("Location") != "/?budget=invalid" {
		t.Errorf("location %q", rec.Header().Get("Location"))
	}
	if rec := postBudget(t, &fakeSetBudget{err: errors.New("disk")}, url.Values{"usd": {"3"}}); rec.Header().Get("Location") != "/?budget=failed" {
		t.Errorf("location %q", rec.Header().Get("Location"))
	}
}

func TestPostBudgetRefusesAHugeBody(t *testing.T) {
	set := &fakeSetBudget{}
	rec := postBudget(t, set, url.Values{"usd": {strings.Repeat("1", 8<<10)}})
	if rec.Header().Get("Location") != "/?budget=invalid" || set.calls != 0 {
		t.Errorf("location %q calls %d", rec.Header().Get("Location"), set.calls)
	}
}

func TestBudgetNotesNameEveryThresholdReachedToday(t *testing.T) {
	for level, keys := range map[domain.BudgetLevel][]string{
		domain.BudgetNone: {},
		domain.BudgetSafe: {},
		domain.BudgetWarn: {"2026-12-06:80"},
		domain.BudgetOver: {"2026-12-06:80", "2026-12-06:100"},
	} {
		check := fakeCheckBudget{Budget: domain.Budget{DailyUSD: 10}, Day: "2026-12-06", Level: level, Spent: 9}
		rec := get(t, newOverviewMux(t, Deps{Overview: &fakeOverview{}, Check: check}), "/api/budget", map[string]string{"Accept-Language": "en"})
		var got struct {
			Notes []struct{ Key, Title, Body string }
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if rec.Header().Get("Cache-Control") != "no-store" || got.Notes == nil || len(got.Notes) != len(keys) {
			t.Fatalf("level %v: %s", level, rec.Body)
		}
		for i, note := range got.Notes {
			if note.Key != keys[i] || note.Title == "" || !strings.Contains(note.Body, "keep running") {
				t.Errorf("note = %+v", note)
			}
		}
	}
}

func TestOverviewShowsTheReportAboveTheAgentsAndNoUsageMenu(t *testing.T) {
	body := overviewPage(t, application.Overview{}, "/", "en")
	report, agents := strings.Index(body, `id="ov4-report-h"`), strings.Index(body, `id="ov4-agents-h"`)
	if report < 0 || agents < 0 || report > agents {
		t.Fatalf("report at %d, agents at %d", report, agents)
	}
	if strings.Contains(body, `class="qw-nav-link" href="/usage"`) {
		t.Fatal("the menu still lists the usage page")
	}
}

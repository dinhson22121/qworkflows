package api

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
)

type fakeHistory struct {
	page      application.HistoryPage
	gotFilter application.HistoryFilter
}

func (f *fakeHistory) Execute(filter application.HistoryFilter, _ time.Time) application.HistoryPage {
	f.gotFilter = filter
	return f.page
}

func newHistoryHandler(t *testing.T, uc HistoryUseCase) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	RegisterHistory(mux, HistoryDeps{
		History:  uc,
		Renderer: mustRenderer(t),
		Bundle:   mustBundle(t),
		Now:      func() time.Time { return testNow },
	})
	return mux
}

func TestHistoryPageRendersRowsLinksAndPagination(t *testing.T) {
	uc := &fakeHistory{page: application.HistoryPage{
		Filter:       application.HistoryFilter{Query: "auth", Status: "finished", Page: 2},
		TotalKnown:   30,
		TotalMatched: 30,
		Page:         2,
		TotalPages:   2,
		Teams:        []string{"dev", "qa"},
		Projects:     []string{"qgate"},
		Rows: []application.HistoryRow{{
			ID:           "agent-9",
			Type:         "code-reviewer",
			Team:         "qa",
			Family:       "opus",
			Task:         "review <script>auth</script>",
			Project:      "qgate",
			Source:       "claude_code",
			Status:       "finished",
			LastActivity: testNow,
			Duration:     5 * time.Minute,
			Tokens:       12345,
			Cost:         1.25,
		}},
	}}
	rec := get(t, newHistoryHandler(t, uc), "/history?q=auth&status=finished&page=2", map[string]string{"Accept-Language": "en"})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if uc.gotFilter.Query != "auth" || uc.gotFilter.Status != "finished" || uc.gotFilter.Page != 2 {
		t.Fatalf("gotFilter = %+v", uc.gotFilter)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`href="/history" aria-current="page"`,
		`href="/agents/agent-9"`,
		`review &lt;script&gt;auth&lt;/script&gt;`,
		`title="12,345"`,
		`12.3K`,
		`$1.25`,
		`Page 2 of 2`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q", want)
		}
	}
}

func TestHistoryPageShowsDistinctEmptyStates(t *testing.T) {
	noneUC := &fakeHistory{page: application.HistoryPage{Page: 1, TotalPages: 1}}
	noneRec := get(t, newHistoryHandler(t, noneUC), "/history", map[string]string{"Accept-Language": "en"})
	if !strings.Contains(noneRec.Body.String(), "No agents recorded yet.") {
		t.Fatalf("expected nothing-yet empty state")
	}

	noMatchUC := &fakeHistory{page: application.HistoryPage{
		Filter:       application.HistoryFilter{Query: "missing", Page: 1},
		TotalKnown:   4,
		TotalMatched: 0,
		Page:         1,
		TotalPages:   1,
	}}
	noMatchRec := get(t, newHistoryHandler(t, noMatchUC), "/history?q=missing", map[string]string{"Accept-Language": "en"})
	body := noMatchRec.Body.String()
	if !strings.Contains(body, "No agents match these filters.") || !strings.Contains(body, `href="/history">Clear filters</a>`) {
		t.Fatalf("expected nothing-matches empty state with clear link")
	}
}

func TestHistoryPageShowsStartingForEmptyModelAndOtherForUnknownModel(t *testing.T) {
	uc := &fakeHistory{page: application.HistoryPage{
		Page:         1,
		TotalPages:   1,
		TotalKnown:   2,
		TotalMatched: 2,
		Rows: []application.HistoryRow{
			{ID: "a1", Type: "lead", Family: "other", Model: "", Status: "running", LastActivity: testNow},
			{ID: "a2", Type: "lead", Family: "other", Model: "custom-model", Status: "finished", LastActivity: testNow},
		},
	}}
	en := get(t, newHistoryHandler(t, uc), "/history", map[string]string{"Accept-Language": "en"}).Body.String()
	if !strings.Contains(en, ">Starting<") || !strings.Contains(en, ">Other<") {
		t.Fatalf("expected Starting for empty model and Other for unknown model in en")
	}
	vi := get(t, newHistoryHandler(t, uc), "/history", map[string]string{"Accept-Language": "vi"}).Body.String()
	if !strings.Contains(vi, ">Đang khởi động<") || !strings.Contains(vi, ">Other<") {
		t.Fatalf("expected Đang khởi động for empty model and Other for unknown model in vi")
	}
}

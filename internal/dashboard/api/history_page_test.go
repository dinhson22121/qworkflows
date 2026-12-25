package api

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
)

type fakeHistory struct {
	page      application.HistoryPage
	gotFilter application.HistoryFilter
	csvBody   string
	csvErr    error
}

func (f *fakeHistory) Execute(filter application.HistoryFilter, _ time.Time) application.HistoryPage {
	f.gotFilter = filter
	return f.page
}

func (f *fakeHistory) ExportCSV(w io.Writer, filter application.HistoryFilter, _ time.Time) error {
	f.gotFilter = filter
	if _, err := io.WriteString(w, f.csvBody); err != nil {
		return err
	}
	return f.csvErr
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

func TestHistoryPageRendersGroupsInspectorAndUnpricedTooltip(t *testing.T) {
	lead := application.HistoryAgent{
		ID:           "lead-1",
		Type:         "lead",
		Family:       "opus",
		Model:        "claude-opus-5-6",
		Task:         "review <script>auth</script>",
		Project:      "qgate",
		Branch:       "feat/QES-147",
		Ticket:       "QES-147",
		Source:       "claude_code",
		Status:       "finished",
		LastActivity: testNow,
		Duration:     5 * time.Minute,
		Tokens:       application.HistoryTokens{Input: 8000, Output: 2000, CacheRead: 2345, Total: 12345},
		Cost:         1.25,
		IsLead:       true,
	}
	sub := application.HistoryAgent{
		ID:           "sub-1",
		Type:         "general-purpose",
		Family:       "gemini",
		Model:        "gemini-4-neon",
		Task:         "verify",
		Project:      "qgate",
		Source:       "agy",
		Status:       "running",
		LastActivity: testNow,
		Duration:     2 * time.Minute,
		Tokens:       application.HistoryTokens{Input: 1000, Output: 500, Total: 1500},
		Unpriced:     true,
		Matched:      true,
	}
	group := application.HistoryGroup{
		ID:           "group:qgate|QES-147",
		Task:         lead.Task,
		Project:      "qgate",
		Branch:       "feat/QES-147",
		Ticket:       "QES-147",
		Sources:      []string{"agy", "claude_code"},
		Status:       "running",
		LastActivity: testNow,
		Duration:     10 * time.Minute,
		Tokens:       application.HistoryTokens{Input: 9000, Output: 2500, CacheRead: 2345, Total: 13845},
		Cost:         1.25,
		Unpriced:     true,
		AgentCount:   2,
		LeadID:       "lead-1",
		PrimaryType:  "lead",
		PrimaryModel: "claude-opus-5-6",
		PrimaryFam:   "opus",
		Models:       []string{"claude-opus-5-6", "gemini-4-neon"},
		Agents:       []application.HistoryAgent{lead, sub},
		AutoOpen:     true,
	}
	uc := &fakeHistory{page: application.HistoryPage{
		Filter:        application.HistoryFilter{Query: "auth", Status: "running", Limit: 50},
		TotalSessions: 30,
		TotalGroups:   60,
		ShownGroups:   1,
		HasMore:       true,
		NextLimit:     100,
		Types:         []string{"lead", "general-purpose"},
		Models:        []string{"claude-opus-5-6", "gemini-4-neon"},
		Sources:       []string{"claude_code", "agy"},
		Projects:      []string{"qgate"},
		Groups:        []application.HistoryGroup{group},
		Selected:      &application.HistorySelection{IsGroup: true, Explicit: true, Group: group},
	}}

	rec := get(t, newHistoryHandler(t, uc), "/history?q=auth&status=running", map[string]string{"Accept-Language": "en"})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`href="/history" aria-current="page"`,
		`href="/history/export.csv?q=auth&amp;status=running"`,
		`review &lt;script&gt;auth&lt;/script&gt;`,
		`Priced part: $1.25`,
		`href="/workspace?agent=lead-1"`,
		`data-copy-id="lead-1"`,
		`Show more`,
		`Work Group Inspector`,
		`QES-147`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q", want)
		}
	}
	for _, forbidden := range []string{`View in Usage`, `files changed`} {
		if strings.Contains(body, forbidden) {
			t.Errorf("body should not contain %q", forbidden)
		}
	}
}

func TestHistoryExportCSVKeepsStatusWhenTheExportFailsAfterFirstByte(t *testing.T) {
	uc := &fakeHistory{csvBody: "id,task\n", csvErr: errors.New("client gone")}
	rec := get(t, newHistoryHandler(t, uc), "/history/export.csv", nil)

	if rec.Code != http.StatusOK || rec.Body.String() != "id,task\n" {
		t.Fatalf("status = %d, body = %q; want the streamed bytes under 200", rec.Code, rec.Body.String())
	}
}

func TestHistoryExportCSVSetsHeadersAndPassesFilters(t *testing.T) {
	uc := &fakeHistory{csvBody: "id,task\nag-1,'=SUM(A1)\n"}
	rec := get(t, newHistoryHandler(t, uc), "/history/export.csv?q=auth&model=claude-opus-5-6&source=agy", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/csv") || !strings.Contains(ct, "utf-8") {
		t.Fatalf("Content-Type = %q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "attachment") {
		t.Fatalf("Content-Disposition = %q", cd)
	}
	if uc.gotFilter.Query != "auth" || uc.gotFilter.Model != "claude-opus-5-6" || uc.gotFilter.Source != "agy" {
		t.Fatalf("gotFilter = %+v", uc.gotFilter)
	}
	if !strings.Contains(rec.Body.String(), "'=SUM(A1)") {
		t.Fatalf("unexpected csv body: %q", rec.Body.String())
	}
}

func TestHistoryPageShowsDistinctEmptyStates(t *testing.T) {
	noneUC := &fakeHistory{page: application.HistoryPage{}}
	noneRec := get(t, newHistoryHandler(t, noneUC), "/history", map[string]string{"Accept-Language": "en"})
	if !strings.Contains(noneRec.Body.String(), "No agents recorded yet.") {
		t.Fatalf("expected nothing-yet empty state")
	}

	noMatchUC := &fakeHistory{page: application.HistoryPage{
		Filter:        application.HistoryFilter{Query: "missing"},
		TotalSessions: 4,
		TotalGroups:   0,
	}}
	noMatchRec := get(t, newHistoryHandler(t, noMatchUC), "/history?q=missing", map[string]string{"Accept-Language": "en"})
	body := noMatchRec.Body.String()
	if !strings.Contains(body, "No agents match these filters.") || !strings.Contains(body, `href="/history">Clear filters</a>`) {
		t.Fatalf("expected nothing-matches empty state with clear link")
	}
}

func TestHistoryPageShowsStartedWhenSublineMatchesTitleAndViWording(t *testing.T) {
	solo := application.HistoryAgent{
		ID:           "agy-1",
		Type:         "lead",
		Family:       "gemini",
		Model:        "gemini-4-neon",
		Task:         "agy",
		Project:      "agy",
		Source:       "agy",
		Status:       "finished",
		FirstSeen:    testNow.Add(-15 * time.Minute),
		LastActivity: testNow,
		Duration:     15 * time.Minute,
		Unpriced:     true,
	}
	group := application.HistoryGroup{
		ID:           "agy-1",
		Task:         "agy",
		Project:      "agy",
		Sources:      []string{"agy"},
		Status:       "finished",
		FirstSeen:    solo.FirstSeen,
		LastActivity: solo.LastActivity,
		Duration:     solo.Duration,
		Unpriced:     true,
		AgentCount:   1,
		LeadID:       "agy-1",
		PrimaryType:  "lead",
		PrimaryModel: "gemini-4-neon",
		PrimaryFam:   "gemini",
		Agents:       []application.HistoryAgent{solo},
	}
	uc := &fakeHistory{page: application.HistoryPage{
		TotalSessions: 1,
		TotalGroups:   1,
		ShownGroups:   1,
		Groups:        []application.HistoryGroup{group},
		Selected:      &application.HistorySelection{IsGroup: false, Explicit: true, Group: group, Agent: solo},
	}}
	rec := get(t, newHistoryHandler(t, uc), "/history?selected=agy-1", map[string]string{"Accept-Language": "vi"})
	body := rec.Body.String()
	for _, want := range []string{
		`bắt đầu `,
		`Mở trong Chat`,
		`Chưa có giá`,
		`Trạng thái: Tất cả`,
		`Loại: Tất cả`,
		`Dự án: Tất cả`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("vi body missing %q", want)
		}
	}
}

func TestHistoryDayFilterStaysInTheFormAndTheExportLink(t *testing.T) {
	uc := &fakeHistory{page: application.HistoryPage{Filter: application.HistoryFilter{Day: "2026-12-25", Limit: 50}}}
	rec := get(t, newHistoryHandler(t, uc), "/history?day=2026-12-25", map[string]string{"Accept-Language": "en"})
	if uc.gotFilter.Day != "2026-12-25" {
		t.Fatalf("filter = %+v", uc.gotFilter)
	}
	expect(t, rec.Body.String(), `name="day" value="2026-12-25"`, `href="/history/export.csv?day=2026-12-25"`, `class="hist-clear-link"`)
}

func TestHistoryOfADaySaysTheFiguresAreForThatDayOnly(t *testing.T) {
	for lang, note := range map[string]string{"en": "Tokens and cost are for this day only.", "vi": "Token và chi phí chỉ tính riêng ngày này."} {
		scoped := &fakeHistory{page: application.HistoryPage{Filter: application.HistoryFilter{Day: "2026-12-25", Limit: 50}}}
		handler := newHistoryHandler(t, &fakeHistory{})
		with := get(t, newHistoryHandler(t, scoped), "/history?day=2026-12-25", map[string]string{"Accept-Language": lang}).Body.String()
		without := get(t, handler, "/history", map[string]string{"Accept-Language": lang}).Body.String()

		if !strings.Contains(with, note) || strings.Contains(without, note) {
			t.Errorf("%s: note = %v without day = %v", lang, strings.Contains(with, note), strings.Contains(without, note))
		}
	}
}

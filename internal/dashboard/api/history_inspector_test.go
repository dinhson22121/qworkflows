package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

func TestFormatFolderPathAndMiddleEllipsis(t *testing.T) {
	home := "/Users/dinhson"
	short := formatFolderPath("/Users/dinhson/Projects/qgate", home)
	if short != "~/Projects/qgate" {
		t.Fatalf("short = %q", short)
	}
	long := formatFolderPath("/Users/dinhson/Projects/linhtinh/qworkflows-wt/QES-157-very-long-folder-name", home)
	if !strings.HasPrefix(long, "~/Projects/") || !strings.Contains(long, "…") || !strings.HasSuffix(long, "folder-name") {
		t.Fatalf("long = %q", long)
	}
	if len([]rune(long)) > 28 {
		t.Fatalf("long folder display = %d runes (%q), want <= 28 so tail stays visible", len([]rune(long)), long)
	}
	if formatFolderPath("/Users/dinhson", home) != "~" {
		t.Fatalf("home itself did not collapse to ~")
	}
}

func TestFormatFolderPathKeepsAbsolutePathsWhenHomeIsRoot(t *testing.T) {
	for _, home := range []string{"/", "//", ""} {
		if got := formatFolderPath("/var/log/app", home); got != "/var/log/app" {
			t.Errorf("home %q: folder = %q", home, got)
		}
	}
}

func TestInspectorSummaryCostWithoutTokensIsNotCalledUnpriced(t *testing.T) {
	page := web.Page{T: func(key string, _ ...any) string { return key }}

	cost, note := inspectorSummaryCost(page, 0, 0, false)

	if cost != "history.cost.na" || note != "" {
		t.Fatalf("cost = %q, note = %q", cost, note)
	}
}

func TestHistoryInspectorRendersRichDetailsAndExtraAgents(t *testing.T) {
	agents := make([]application.HistoryAgent, 0, 14)
	for i := range 14 {
		role := "general-purpose"
		isLead := false
		cost := 0.004
		unpriced := false
		if i == 0 {
			role = "lead"
			isLead = true
			cost = 3.20
		}
		if i == 1 {
			cost = 0
			unpriced = true
		}
		var breakdown []application.HistoryModelShare
		if i == 0 {
			breakdown = []application.HistoryModelShare{
				{Model: "claude-opus-5-6", Family: "opus", Tokens: 1200, Percent: 71, Cost: 2.80},
				{Model: "claude-sonnet-5-5", Family: "sonnet", Tokens: 500, Percent: 29, Cost: 0.40},
			}
		}
		status := "finished"
		if i == 0 {
			status = "running"
		}
		agents = append(agents, application.HistoryAgent{
			ID:             fmt.Sprintf("ag-%02d", i),
			Type:           role,
			Family:         "opus",
			Model:          "claude-opus-5-6",
			Task:           "task",
			Description:    strings.Repeat("Detailed task description line.\n", 8),
			Project:        "qworkflows",
			Cwd:            "/Users/dev/Projects/linhtinh/qworkflows-wt/QES-157",
			Branch:         "feat/QES-157-history-details",
			Ticket:         "QES-157",
			Source:         "claude_code",
			Status:         status,
			FirstSeen:      testNow.Add(-90 * time.Minute),
			LastActivity:   testNow.Add(-1 * time.Minute),
			Duration:       5 * time.Minute,
			Tokens:         application.HistoryTokens{Input: 1000, Output: 500, CacheRead: 200, Total: 1700},
			Cost:           cost,
			Unpriced:       unpriced,
			IsLead:         isLead,
			ModelBreakdown: breakdown,
		})
	}
	group := application.HistoryGroup{
		ID:              "group:QES-157",
		Task:            "QES-157 richer details",
		Description:     agents[0].Description,
		Project:         "qworkflows",
		Cwd:             agents[0].Cwd,
		Branch:          "feat/QES-157-history-details",
		Ticket:          "QES-157",
		Sources:         []string{"claude_code"},
		Status:          "finished",
		FirstSeen:       testNow.Add(-90 * time.Minute),
		LastActivity:    testNow.Add(-1 * time.Minute),
		Duration:        89 * time.Minute,
		WorkingDuration: 70 * time.Minute,
		Tokens:          application.HistoryTokens{Input: 14000, Output: 7000, CacheRead: 2800, Total: 23800},
		Cost:            3.25,
		Unpriced:        false,
		AgentCount:      14,
		LeadID:          "ag-00",
		ModelBreakdown: []application.HistoryModelShare{
			{Model: "claude-opus-5-6", Family: "opus", Tokens: 20000, Percent: 84, Cost: 3.25},
			{Model: "gemini-4-neon", Family: "gemini", Tokens: 3800, Percent: 16, Unpriced: true},
		},
		Agents: agents,
	}
	uc := &fakeHistory{page: application.HistoryPage{
		Groups:   []application.HistoryGroup{group},
		Selected: &application.HistorySelection{IsGroup: true, Explicit: true, Group: group},
	}}

	rec := get(t, newHistoryHandler(t, uc), "/history", map[string]string{"Accept-Language": "vi"})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`data-details-key="hist-cost:group:QES-157"`,
		`data-details-key="hist-more-agents:group:QES-157"`,
		`data-details-key="hist-desc:group:QES-157"`,
		`hist-agent-select`,
		`hist-agent-live-dot`,
		`Opus 5.6 &#43;1`,
		`Opus 5.6, Sonnet 5.5`,
		`1 phút trước`,
		`Tổng thời gian làm việc của các agent`,
		`hist-model-bar`,
		`pct-84`,
		`pct-16`,
		`Chưa có giá`,
		`≈&lt;$0.01`,
		`n/a`,
		`Xem thêm (2)`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in rendered inspector HTML", want)
		}
	}
	if strings.Contains(body, `<dt>Trạng thái</dt>`) {
		t.Errorf("duplicate status row should not be rendered in kv list")
	}
}

func TestInspectorHeadTextAvoidsDuplicateTicket(t *testing.T) {
	eb, _, title := inspectorHeadText("QES-157", "ag-1", "QES-157", "QES-157 richer details\nsecond line")
	if eb != "QES-157" || title != "richer details" {
		t.Fatalf("got eyebrow=%q title=%q, want QES-157 / richer details", eb, title)
	}
	eb2, _, title2 := inspectorHeadText("QES-157", "ag-1", "QES-157", "QES-157")
	if eb2 != "" || title2 != "QES-157" {
		t.Fatalf("got eyebrow=%q title=%q, want empty eyebrow when title equals ticket", eb2, title2)
	}
}

func TestHistoryRowsCarryNoUnusedCellLabels(t *testing.T) {
	uc := &fakeHistory{page: application.HistoryPage{Groups: []application.HistoryGroup{{
		ID:         "group:QES-1",
		AgentCount: 2,
		AutoOpen:   true,
		Agents:     []application.HistoryAgent{{ID: "a1"}, {ID: "a2"}},
	}}}}

	rec := get(t, newHistoryHandler(t, uc), "/history", nil)

	if body := rec.Body.String(); !strings.Contains(body, "hist-child-row") || strings.Contains(body, "data-label=") {
		t.Fatalf("child rows missing or cells still labelled")
	}
}

func TestHistoryRendersAgentRowsOnlyForOpenGroups(t *testing.T) {
	for _, open := range []bool{false, true} {
		uc := &fakeHistory{page: application.HistoryPage{Groups: []application.HistoryGroup{{ID: "g1", AgentCount: 2, AutoOpen: open, Agents: []application.HistoryAgent{{ID: "a1"}, {ID: "a2"}}}}}}

		body := get(t, newHistoryHandler(t, uc), "/history", nil).Body.String()

		if got := strings.Count(body, `data-agent-id="a`); (got == 2) != open || (!open && strings.Contains(body, "hist-child-row")) {
			t.Fatalf("open=%v rendered %d agent rows:\n%s", open, got, body)
		}
		if !strings.Contains(body, `data-group-toggle="g1"`) || !strings.Contains(body, `href="/history?open=g1"`) {
			t.Fatalf("toggle link missing: %s", body)
		}
		if !strings.Contains(body, `id="live-indicator"`) {
			t.Fatalf("no load error indicator: %s", body)
		}
	}
}

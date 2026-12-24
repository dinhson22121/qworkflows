package api

import (
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

func TestTokensOrNotAvailableShowsPlaceholderForZero(t *testing.T) {
	page := testPage(t, i18n.EN)

	if got := tokensOrNotAvailable(page, 0); got != "n/a" {
		t.Errorf("zero tokens = %q", got)
	}
	if got := tokensOrNotAvailable(page, 1234); got != "1.2K" {
		t.Errorf("tokens = %q", got)
	}
}

func TestWorkCardDedupesProjectTitleAndCollapsesExtraRoles(t *testing.T) {
	page := testPage(t, i18n.EN)
	roles := make([]application.Role, 8)
	for i := range roles {
		roles[i] = application.Role{Family: "opus", AgentType: "worker", Tokens: 1000}
	}
	card := workCardOf(page, application.WorkCard{
		Key:     "linhtinh",
		Project: "linhtinh",
		Title:   "linhtinh",
		Sources: []string{"claude_code"},
		Roles:   roles,
	})
	if card.Heading != "linhtinh · Claude Code" {
		t.Errorf("Heading = %q, want no duplicate project", card.Heading)
	}
	if len(card.Roles) != 6 || len(card.ExtraRoles) != 2 || card.ExtraRolesLabel != "+2 more agents" {
		t.Errorf("roles = %d, extra = %d (%q)", len(card.Roles), len(card.ExtraRoles), card.ExtraRolesLabel)
	}
}

func TestOverviewRangeCaptionsAndPlurals(t *testing.T) {
	page := testPage(t, i18n.EN)
	todayKPIs := kpiViews(page, application.KPIs{Leads: 1, Subagents: 1, Projects: 1, Tokens: 12300, TopFamily: "fable", TopFamilyPercent: 100}, application.RangeToday)
	if todayKPIs[0].Note != "1 lead · 1 subagent" {
		t.Errorf("running note = %q", todayKPIs[0].Note)
	}
	if todayKPIs[2].Label != "Tokens today" || todayKPIs[2].Value != "12.3K" || todayKPIs[2].ValueTitle != "12,300" {
		t.Errorf("tokens KPI = %+v", todayKPIs[2])
	}
	if todayKPIs[3].Note != "1 project" {
		t.Errorf("sessions note = %q", todayKPIs[3].Note)
	}
	weekKPIs := kpiViews(page, application.KPIs{}, application.RangeWeek)
	if weekKPIs[2].Label != "Tokens (7 days)" {
		t.Errorf("week KPI label = %q", weekKPIs[2].Label)
	}
}

func TestCostOrEmptyHidesCostWithoutTokens(t *testing.T) {
	page := testPage(t, i18n.EN)

	if got := costOrEmpty(page, application.Role{Tokens: 0, Cost: 2}); got != "" {
		t.Errorf("cost without tokens = %q", got)
	}
	if got := costOrEmpty(page, application.Role{Tokens: 10, Cost: 2}); got != "≈$2.00" {
		t.Errorf("cost = %q", got)
	}
}

func TestRoleViewUsesAgentTypeAndFamilyDetail(t *testing.T) {
	page := testPage(t, i18n.EN)

	views := roleViews(page, []application.Role{
		{Family: "haiku", AgentType: "tdd-guide", Tokens: 3100, Cost: 0.03, Duration: 6 * time.Minute},
		{AgentType: "GitHub Actions"},
	})

	if views[0].Detail != "Haiku" || views[0].Dot != "ov-dot fam-haiku" || views[0].Role != "tdd-guide" {
		t.Errorf("first role = %+v", views[0])
	}
	if views[1].Role != "GitHub Actions" || views[1].Dot != "ov-dot fam-other" || views[1].Tokens != "n/a" {
		t.Errorf("second role = %+v", views[1])
	}
}

func TestWorkCardStatusAndPathReflectState(t *testing.T) {
	page := testPage(t, i18n.VI)

	running := workCardOf(page, application.WorkCard{Running: true, Path: "~/wt", Branch: "TM-17"})
	finished := workCardOf(page, application.WorkCard{Running: false})

	if running.StatusClass != "ov-status is-running" || running.StatusLabel != "Đang chạy" {
		t.Errorf("running status = %q / %q", running.StatusClass, running.StatusLabel)
	}
	if finished.StatusClass != "ov-status" || finished.StatusLabel != "Đã xong" {
		t.Errorf("finished status = %q / %q", finished.StatusClass, finished.StatusLabel)
	}
	if running.Path != "~/wt @ TM-17" {
		t.Errorf("path = %q", running.Path)
	}
}

func TestAgentCardWithoutIDHasNoLink(t *testing.T) {
	page := testPage(t, i18n.VI)

	card := agentCardOf(page, application.AgentCard{Family: "sonnet", Type: "test agent", Duration: 4 * time.Minute, Tokens: 5400}, testNow)

	if card.Href != "" {
		t.Errorf("href = %q, want empty", card.Href)
	}
	if card.Initial != "S" || card.FamilyClass != famSonnet || card.Who != "Sonnet · test agent" {
		t.Errorf("card = %+v", card)
	}
}

func TestRangeOptionsMarkOnlyActiveRange(t *testing.T) {
	page := testPage(t, i18n.EN)

	options := rangeOptions(page, application.RangeWeek)

	if len(options) != 3 || options[2].ID != "week" || !options[2].Active || options[0].Active {
		t.Errorf("range options = %+v", options)
	}
}

func TestKPIWaitingNoteCountsAgentsWaitingForTheUser(t *testing.T) {
	page := testPage(t, i18n.VI)

	if got := waitingNote(page, 0); got != "Không agent nào chờ bạn" {
		t.Errorf("note without waiting agents = %q", got)
	}
	if got := waitingNote(page, 2); got != "2 agent đang chờ bạn" {
		t.Errorf("note with waiting agents = %q", got)
	}
}

func TestRoomViewShowsWorkAndLiveActivity(t *testing.T) {
	started := testNow.Add(-3 * time.Minute)
	card := application.AgentCard{ID: "x", Type: "lead", Task: "feat/TM-17", Started: started, Activity: application.Activity{Kind: "testing", Detail: "go test ./...", Since: testNow.Add(-40 * time.Second)}}

	rooms := roomViews(testPage(t, i18n.EN), []application.Room{{Name: "TM-17", Branch: "feat/TM-17", Project: "thiepmoi", Agents: []application.AgentCard{card}}}, testNow)

	if rooms[0].Name != "TM-17" || !strings.HasPrefix(rooms[0].Detail, "thiepmoi · feat/TM-17") {
		t.Errorf("room = %+v", rooms[0])
	}
	got := rooms[0].Agents[0]
	want := activityView{Label: "Running tests", Detail: "go test ./...", Class: "act-testing", Since: sinceMillis(testNow.Add(-40 * time.Second)), Age: "40s"}
	if got.Activity != want || got.Since != sinceMillis(started) || got.Task != "" {
		t.Errorf("card = %+v, want activity %+v", got, want)
	}
}

func TestCostWithoutAKnownPriceIsNotShownAsZero(t *testing.T) {
	page := testPage(t, i18n.EN)
	for name, got := range map[string]string{"table": costLabel(page, 10, 0), "approx": approxCost(page, 10, 0)} {
		if got != page.T(keyCostUnknown) || got == keyCostUnknown {
			t.Errorf("%s cost = %q", name, got)
		}
	}
	if got := costLabel(page, 0, 0); got != page.Money(0) {
		t.Errorf("cost without tokens = %q", got)
	}
}

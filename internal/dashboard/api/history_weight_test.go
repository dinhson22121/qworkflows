package api

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

const maxHistoryPageBytes = 1 << 20

func weightyHistory() application.HistoryPage {
	var page application.HistoryPage
	page.Filter.Limit = 200
	for i := range 200 {
		id := fmt.Sprintf("group:session|00000000-0000-0000-0000-%012d", i)
		group := application.HistoryGroup{ID: id, Task: "QES-168 a task title of ordinary length", Project: "qworkflows", AgentCount: 10, AutoOpen: i < 50}
		for j := range 10 {
			group.Agents = append(group.Agents, application.HistoryAgent{ID: fmt.Sprintf("agent-%04d%012d", i, j), Task: "review the change and report findings", Project: "qworkflows", Model: "claude-sonnet-5-5"})
		}
		if group.AutoOpen {
			page.Filter.Open = append(page.Filter.Open, id)
		}
		page.Groups = append(page.Groups, group)
	}
	return page
}

func TestHistoryWithFiftyOpenGroupsStaysUnderOneMegabyte(t *testing.T) {
	uc := &fakeHistory{page: weightyHistory()}

	body := get(t, newHistoryHandler(t, uc), "/history", nil).Body.String()

	if got := strings.Count(body, `class="hist-child-row`); got != 500 {
		t.Fatalf("child rows = %d, want 500", got)
	}
	if len(body) >= maxHistoryPageBytes {
		t.Fatalf("page is %d bytes, want under %d", len(body), maxHistoryPageBytes)
	}
}

func TestHistoryLinksCarryOnlyTheirOwnGroup(t *testing.T) {
	uc := &fakeHistory{page: application.HistoryPage{
		Filter: application.HistoryFilter{Query: "x", Open: []string{"g1", "g2"}},
		Groups: []application.HistoryGroup{
			{ID: "g1", AgentCount: 2, AutoOpen: true, Agents: []application.HistoryAgent{{ID: "a1"}, {ID: "a2"}}},
			{ID: "g3", AgentCount: 2, Agents: []application.HistoryAgent{{ID: "a3"}, {ID: "a4"}}},
		},
	}}

	body := get(t, newHistoryHandler(t, uc), "/history?q=x", nil).Body.String()

	for _, want := range []string{
		"/history?open=g1&q=x&selected=g1",
		"/history?q=x&selected=a1",
		"/history?q=x&selected=g3",
		"/history?open=g3&q=x",
		"/history?q=x",
	} {
		if !strings.Contains(body, `href="`+strings.ReplaceAll(want, "&", "&amp;")+`"`) {
			t.Errorf("missing link %s", want)
		}
	}
	if strings.Contains(body, url.QueryEscape("g2")+"&amp;open=") || strings.Contains(body, "data-select-href") {
		t.Errorf("a row link repeats the open list or a second address")
	}
}

func TestHistoryBuildsNoAgentViewsForClosedGroups(t *testing.T) {
	data := weightyHistory()
	view := historyGroupViews(testPage(t, i18n.EN), data.Groups, data.Filter, "")

	if len(view[0].Agents) != 10 || view[199].Agents != nil {
		t.Fatalf("open group has %d agent views, closed group %d", len(view[0].Agents), len(view[199].Agents))
	}
}

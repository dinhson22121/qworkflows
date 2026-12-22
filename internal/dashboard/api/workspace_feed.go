package api

import (
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

type feedView struct {
	Time string
	Team string
	Text string
}

type workspaceModelView struct {
	Name       string
	Total      string
	TotalTitle string
	Bar        string
}

func feedViews(page web.Page, entries []application.FeedEntry, now time.Time) []feedView {
	views := make([]feedView, 0, len(entries))
	for _, entry := range entries {
		views = append(views, feedView{
			Time: feedTime(page, entry.At, now),
			Team: teamLabel(page, entry.Team),
			Text: feedText(page, entry),
		})
	}
	return views
}

func feedTime(page web.Page, at, now time.Time) string {
	y1, m1, d1 := at.Local().Date()
	y2, m2, d2 := now.Local().Date()
	if y1 == y2 && m1 == m2 && d1 == d2 {
		return page.Clock(at)
	}
	return page.DateTime(at)
}

func feedText(page web.Page, entry application.FeedEntry) string {
	if entry.Kind == application.FeedStarted {
		return page.T(wsKeyFeedStarted, entry.Text)
	}
	return joinNonEmpty(dotSeparator, page.T(wsKeyFeedFinished), entry.Text)
}

func workspaceModelViews(page web.Page, models []application.ModelUsage) []workspaceModelView {
	views := make([]workspaceModelView, 0, len(models))
	for _, model := range models {
		views = append(views, workspaceModelView{
			Name:       familyLabel(model.Family),
			Total:      page.Compact(model.Tokens),
			TotalTitle: page.Num(model.Tokens),
			Bar:        joinNonEmpty(" ", fillBase, backgroundClass(model.Family), pctClass(model.Percent)),
		})
	}
	return views
}

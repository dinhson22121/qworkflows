package api

import (
	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const consoleTimeLayout = "15:04:05"

type consoleLineView struct {
	Text string
}

func consoleViews(page web.Page, lines []application.ConsoleLine) []consoleLineView {
	views := make([]consoleLineView, 0, len(lines))
	for _, line := range lines {
		text := line.Detail
		if text == "" {
			text = page.T(keyActivityPrefix + line.Kind)
		}
		views = append(views, consoleLineView{
			Text: "[" + line.At.Local().Format(consoleTimeLayout) + "] " + typeLabel(page, line.Type) + ": " + text,
		})
	}
	return views
}

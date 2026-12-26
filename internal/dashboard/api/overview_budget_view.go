package api

import (
	"strings"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const tokensPerMillion = 1_000_000

type insightView struct {
	State        string
	StateClass   string
	Alerts       string
	Left         string
	Limits       []meterView
	Offer        string
	Unpriced     string
	Approvals    string
	ApprovalHref string
	Saved        string
	USD          string
	Tokens       string
	Range        string
}

var levelNames = map[domain.BudgetLevel]string{
	domain.BudgetSafe: "safe",
	domain.BudgetWarn: "warn",
	domain.BudgetOver: "over",
}

var levelThresholds = map[domain.BudgetLevel][]int{
	domain.BudgetWarn: {80},
	domain.BudgetOver: {80, 100},
}

func levelName(level domain.BudgetLevel) string { return levelNames[level] }

func newInsightView(page web.Page, ov application.Overview, waiting int, waitingHref string) insightView {
	budget := ov.Budget
	view := insightView{
		USD:    formatAmount(budget.DailyUSD),
		Tokens: formatAmount(float64(budget.DailyTokens) / tokensPerMillion),
		Range:  rangeParam(ov.Days),
	}
	if waiting > 0 {
		view.Approvals, view.ApprovalHref = page.T("overview.hub.approvals", waiting), waitingHref
	}
	if budget.Level == domain.BudgetNone {
		view.StateClass = "is-none"
		view.State = page.T("overview.v4.budget.not_set")
		view.Alerts = page.T("overview.v4.budget.alerts", 0)
		view.Left = "–"
		view.Limits = limitMeters(page, ov.Limits)
		return view
	}
	view.StateClass = "is-" + levelName(budget.Level)
	view.State = page.T("overview.v4.budget.state." + levelName(budget.Level))
	view.Alerts = page.T("overview.v4.budget.alerts", len(levelThresholds[budget.Level]))
	var left []string
	if budget.DailyUSD > 0 {
		left = append(left, page.Money(max(budget.DailyUSD-budget.Spent, 0)))
		if ov.Today.Unpriced > 0 {
			view.Unpriced = page.T("overview.v4.budget.unpriced")
		}
	}
	if budget.DailyTokens > 0 {
		rest := page.Compact(max(budget.DailyTokens-budget.Tokens, 0))
		left = append(left, page.T("overview.agent.tokens", rest))
	}
	view.Left = strings.Join(left, dotSeparator)
	return view
}

func budgetOutcome(page web.Page, outcome string) string {
	switch outcome {
	case outcomeSaved:
		return page.T("overview.v4.budget.saved")
	case outcomeInvalid:
		return page.T("overview.v4.budget.invalid")
	case outcomeFailed:
		return page.T("overview.v4.budget.failed")
	}
	return ""
}

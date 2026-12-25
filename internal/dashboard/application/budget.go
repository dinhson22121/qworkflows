package application

import (
	"fmt"
	"log"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

type BudgetReader interface {
	Load() (domain.Budget, error)
}

type BudgetStore interface {
	BudgetReader
	Save(budget domain.Budget) error
}

type BudgetStatus struct {
	domain.Budget
	Day    string
	Level  domain.BudgetLevel
	Spent  float64
	Tokens int64
}

func (s BudgetStatus) USDPercent() int { return s.Budget.USDPercent(s.Spent) }

func (s BudgetStatus) TokenPercent() int { return s.Budget.TokenPercent(s.Tokens) }

func loadBudget(reader BudgetReader) domain.Budget {
	if reader == nil {
		return domain.Budget{}
	}
	budget, err := reader.Load()
	if err != nil {
		log.Printf("dashboard: load budget: %v", err)
		return domain.Budget{}
	}
	return budget
}

func budgetStatus(budget domain.Budget, today UsageTally, now time.Time) BudgetStatus {
	return BudgetStatus{
		Budget: budget,
		Day:    now.Format(domain.DayLayout),
		Level:  budget.Level(today.Cost, today.Tokens),
		Spent:  today.Cost,
		Tokens: today.Tokens,
	}
}

type SetBudget struct {
	Store BudgetStore
}

func (s SetBudget) Execute(usd float64, tokens int64) error {
	budget, err := domain.NewBudget(usd, tokens)
	if err != nil {
		return err
	}
	if err := s.Store.Save(budget); err != nil {
		return fmt.Errorf("save budget: %w", err)
	}
	return nil
}

type CheckBudget struct {
	Agents  AgentLister
	Prices  domain.PriceList
	Budgets BudgetReader
}

func (c CheckBudget) Execute(now time.Time) BudgetStatus {
	budget := loadBudget(c.Budgets)
	if budget.IsEmpty() {
		return budgetStatus(budget, UsageTally{}, now)
	}
	report := BuildUsage{Agents: c.Agents, Prices: c.Prices}.Execute(UsageQuery{}, now)
	return budgetStatus(budget, report.Chosen.UsageTally, now)
}

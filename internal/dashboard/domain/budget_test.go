package domain

import (
	"errors"
	"math"
	"testing"
)

func TestNewBudgetRefusesValuesThatMakeNoSense(t *testing.T) {
	for name, tt := range map[string]struct {
		usd    float64
		tokens int64
	}{
		"negative money":  {usd: -1},
		"negative tokens": {tokens: -1},
		"not a number":    {usd: math.NaN()},
		"infinite":        {usd: math.Inf(1)},
		"huge money":      {usd: MaxDailyUSD * 2},
		"huge tokens":     {tokens: MaxDailyTokens + 1},
	} {
		if _, err := NewBudget(tt.usd, tt.tokens); !errors.Is(err, ErrInvalidBudget) {
			t.Errorf("%s: err = %v, want ErrInvalidBudget", name, err)
		}
	}
}

func TestBudgetLevels(t *testing.T) {
	both, err := NewBudget(100, 1000)
	if err != nil {
		t.Fatal(err)
	}
	for name, tt := range map[string]struct {
		budget Budget
		usd    float64
		tokens int64
		want   BudgetLevel
	}{
		"no budget":          {budget: Budget{}, usd: 5000, tokens: 5000, want: BudgetNone},
		"well below":         {budget: both, usd: 10, tokens: 100, want: BudgetSafe},
		"just under 80":      {budget: both, usd: 79.99, want: BudgetSafe},
		"80 by money":        {budget: both, usd: 80, want: BudgetWarn},
		"80 by tokens":       {budget: both, tokens: 800, want: BudgetWarn},
		"100 wins over 80":   {budget: both, usd: 85, tokens: 1000, want: BudgetOver},
		"tokens only budget": {budget: Budget{DailyTokens: 10}, usd: 5000, tokens: 1, want: BudgetSafe},
	} {
		if got := tt.budget.Level(tt.usd, tt.tokens); got != tt.want {
			t.Errorf("%s: level = %v, want %v", name, got, tt.want)
		}
	}
}

func TestBudgetShares(t *testing.T) {
	budget := Budget{DailyUSD: 2000, DailyTokens: 1000}
	if got := budget.USDPercent(1482.5); got != 74 {
		t.Errorf("usd percent = %d, want 74", got)
	}
	if got := budget.TokenPercent(1100); got != 110 {
		t.Errorf("token percent = %d, want 110", got)
	}
	if got := (Budget{}).USDPercent(5); got != 0 {
		t.Errorf("no limit percent = %d, want 0", got)
	}
	if !(Budget{}).IsEmpty() || budget.IsEmpty() {
		t.Error("only a budget without limits is empty")
	}
}

func TestTinyBudgetIsRefusedAndPercentIsCapped(t *testing.T) {
	if _, err := NewBudget(1e-22, 0); !errors.Is(err, ErrInvalidBudget) {
		t.Errorf("tiny budget: err = %v, want ErrInvalidBudget", err)
	}
	if _, err := NewBudget(MinDailyUSD, 0); err != nil {
		t.Errorf("smallest budget: err = %v", err)
	}
	tiny := Budget{DailyUSD: 1e-22, DailyTokens: 1}
	if usd, tokens := tiny.USDPercent(5.86), tiny.TokenPercent(MaxDailyTokens); usd != maxPercent || tokens != maxPercent {
		t.Errorf("percent = %d, %d, want both %d", usd, tokens, maxPercent)
	}
}

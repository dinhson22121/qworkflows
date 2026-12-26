package domain

import (
	"errors"
	"math"
)

const (
	MinDailyUSD    = 0.01
	MaxDailyUSD    = 1e9
	MaxDailyTokens = int64(1e15)

	warnShare  = 0.8
	maxPercent = 9999
)

var ErrInvalidBudget = errors.New("invalid daily budget")

type Budget struct {
	DailyUSD    float64
	DailyTokens int64
}

type BudgetLevel int

const (
	BudgetNone BudgetLevel = iota
	BudgetSafe
	BudgetWarn
	BudgetOver
)

func NewBudget(usd float64, tokens int64) (Budget, error) {
	tooSmall := usd > 0 && usd < MinDailyUSD
	if math.IsNaN(usd) || usd < 0 || tooSmall || usd > MaxDailyUSD || tokens < 0 || tokens > MaxDailyTokens {
		return Budget{}, ErrInvalidBudget
	}
	return Budget{DailyUSD: usd, DailyTokens: tokens}, nil
}

func (b Budget) IsEmpty() bool {
	return b.DailyUSD <= 0 && b.DailyTokens <= 0
}

func (b Budget) Level(spentUSD float64, tokens int64) BudgetLevel {
	if b.IsEmpty() {
		return BudgetNone
	}
	share := max(shareOf(spentUSD, b.DailyUSD), shareOf(float64(tokens), float64(b.DailyTokens)))
	switch {
	case share >= 1:
		return BudgetOver
	case share >= warnShare:
		return BudgetWarn
	}
	return BudgetSafe
}

func (b Budget) USDPercent(spentUSD float64) int {
	return percentOf(spentUSD, b.DailyUSD)
}

func (b Budget) TokenPercent(tokens int64) int {
	return percentOf(float64(tokens), float64(b.DailyTokens))
}

func percentOf(used, limit float64) int {
	return int(min(shareOf(used, limit)*percentScale, maxPercent))
}

func shareOf(used, limit float64) float64 {
	if limit <= 0 {
		return 0
	}
	return used / limit
}

package infrastructure

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

const budgetTempNames = ".budget-*.json"

var _ application.BudgetStore = BudgetFile{}

type BudgetFile struct {
	Path string
}

type budgetDocument struct {
	DailyUSD    float64 `json:"daily_usd,omitempty"`
	DailyTokens int64   `json:"daily_tokens,omitempty"`
}

func (f BudgetFile) Load() (domain.Budget, error) {
	file, err := os.Open(f.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return domain.Budget{}, nil
	}
	if err != nil {
		return domain.Budget{}, fmt.Errorf("open budget file: %w", err)
	}
	defer file.Close()
	var document budgetDocument
	if err := json.NewDecoder(io.LimitReader(file, maxLimitsBytes)).Decode(&document); err != nil {
		return domain.Budget{}, fmt.Errorf("read budget file: %w", err)
	}
	return domain.NewBudget(document.DailyUSD, document.DailyTokens)
}

func (f BudgetFile) Save(budget domain.Budget) error {
	data, err := json.Marshal(budgetDocument{DailyUSD: budget.DailyUSD, DailyTokens: budget.DailyTokens})
	if err != nil {
		return fmt.Errorf("encode budget: %w", err)
	}
	return replaceFile(f.Path, budgetTempNames, data)
}

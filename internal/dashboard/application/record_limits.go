package application

import (
	"errors"
	"fmt"
	"log/slog"

	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

type RecordLimits struct {
	Store LimitsStore
}

func (uc RecordLimits) Execute(reported domain.UsageLimits) error {
	if reported.IsEmpty() {
		return nil
	}
	err := uc.Store.Update(func(saved domain.UsageLimits) domain.UsageLimits {
		return saved.UpdatedWith(reported)
	})
	if errors.Is(err, ErrLimitsBusy) {
		slog.Warn("usage limits not saved: another session holds the file")
		return nil
	}
	if err != nil {
		return fmt.Errorf("save usage limits: %w", err)
	}
	return nil
}

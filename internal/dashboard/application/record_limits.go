package application

import (
	"errors"
	"fmt"

	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

type RecordLimits struct {
	Store LimitsStore
}

func (uc RecordLimits) Execute(reported domain.UsageLimits) error {
	if reported.IsEmpty() {
		return nil
	}
	saved, err := uc.Store.Load()
	if errors.Is(err, ErrCorruptLimits) {
		saved = domain.UsageLimits{}
	} else if err != nil {
		return fmt.Errorf("load usage limits: %w", err)
	}
	if err := uc.Store.Save(saved.UpdatedWith(reported)); err != nil {
		return fmt.Errorf("save usage limits: %w", err)
	}
	return nil
}

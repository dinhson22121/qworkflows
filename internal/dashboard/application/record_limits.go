package application

import (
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
	if err != nil {
		saved = domain.UsageLimits{}
	}
	if err := uc.Store.Save(saved.UpdatedWith(reported)); err != nil {
		return fmt.Errorf("save usage limits: %w", err)
	}
	return nil
}

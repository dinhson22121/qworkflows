package application

import (
	"errors"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

type memoryLimits struct {
	saved   domain.UsageLimits
	loadErr error
	saveErr error
	saves   int
}

func (m *memoryLimits) Load() (domain.UsageLimits, error) { return m.saved, m.loadErr }

func (m *memoryLimits) Save(limits domain.UsageLimits) error {
	m.saves++
	m.saved = limits
	return m.saveErr
}

func TestRecordLimitsKeepsTheSavedWindowThatWasNotReported(t *testing.T) {
	seven := &domain.LimitWindow{UsedPercent: 40}
	five := &domain.LimitWindow{UsedPercent: 5}
	store := &memoryLimits{saved: domain.UsageLimits{SevenDay: seven}}

	if err := (RecordLimits{Store: store}).Execute(domain.UsageLimits{FiveHour: five}); err != nil {
		t.Fatal(err)
	}

	if store.saved.FiveHour != five || store.saved.SevenDay != seven {
		t.Errorf("saved = %+v", store.saved)
	}
}

func TestRecordLimitsWritesNothingWithoutNumbers(t *testing.T) {
	store := &memoryLimits{}

	if err := (RecordLimits{Store: store}).Execute(domain.UsageLimits{}); err != nil || store.saves != 0 {
		t.Errorf("error = %v, saves = %d", err, store.saves)
	}
}

func TestRecordLimitsKeepsAFileItCannotRead(t *testing.T) {
	store := &memoryLimits{loadErr: errors.New("permission denied")}

	err := (RecordLimits{Store: store}).Execute(domain.UsageLimits{FiveHour: &domain.LimitWindow{}})

	if err == nil || store.saves != 0 {
		t.Errorf("error = %v, saves = %d", err, store.saves)
	}
}

func TestRecordLimitsReplacesACorruptFileAndReportsSaveErrors(t *testing.T) {
	failure := errors.New("disk full")
	store := &memoryLimits{loadErr: ErrCorruptLimits, saveErr: failure}

	err := (RecordLimits{Store: store}).Execute(domain.UsageLimits{FiveHour: &domain.LimitWindow{}})

	if store.saves != 1 || !errors.Is(err, failure) {
		t.Errorf("saves = %d, error = %v", store.saves, err)
	}
}

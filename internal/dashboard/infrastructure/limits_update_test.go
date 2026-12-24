package infrastructure

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

func TestLimitsFileUpdateRefusesWhileAnotherUpdateHoldsTheLock(t *testing.T) {
	store := LimitsFile{Path: filepath.Join(t.TempDir(), "limits.json")}
	var nested error
	started := time.Now()

	err := store.Update(func(saved domain.UsageLimits) domain.UsageLimits {
		nested = store.Update(func(domain.UsageLimits) domain.UsageLimits { return domain.UsageLimits{} })
		return saved
	})

	if err != nil {
		t.Fatalf("outer Update() error = %v", err)
	}
	if !errors.Is(nested, application.ErrLimitsBusy) {
		t.Fatalf("nested Update() error = %v, want ErrLimitsBusy", nested)
	}
	if time.Since(started) > 5*time.Second {
		t.Fatal("a busy limits file blocked the caller too long")
	}
}

func TestLimitsFileUpdateMergesOverTheSavedFile(t *testing.T) {
	store := LimitsFile{Path: filepath.Join(t.TempDir(), "limits.json")}
	five := &domain.LimitWindow{UsedPercent: 5}
	if err := store.Save(domain.UsageLimits{FiveHour: five}); err != nil {
		t.Fatal(err)
	}

	err := store.Update(func(saved domain.UsageLimits) domain.UsageLimits {
		if saved.FiveHour != nil {
			return domain.UsageLimits{SevenDay: &domain.LimitWindow{UsedPercent: 40}, FiveHour: saved.FiveHour}
		}
		return domain.UsageLimits{}
	})

	got, _ := store.Load()
	if err != nil || got.FiveHour == nil || got.SevenDay == nil {
		t.Fatalf("Update() = %v, saved = %+v; want both windows kept", err, got)
	}
}

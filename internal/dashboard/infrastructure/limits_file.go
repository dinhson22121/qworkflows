package infrastructure

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

const (
	limitsDirMode    = 0o700
	maxLimitsBytes   = 64 << 10
	limitsTempNames  = ".limits-*.json"
	limitsLockSuffix = ".lock"
	limitsLockWait   = 200 * time.Millisecond
	limitsLockPoll   = 10 * time.Millisecond
	privateFileMode  = 0o600
)

var _ application.LimitsStore = LimitsFile{}

type LimitsFile struct {
	Path string
}

type limitsDocument struct {
	FiveHour *limitWindowDocument `json:"five_hour,omitempty"`
	SevenDay *limitWindowDocument `json:"seven_day,omitempty"`
}

type limitWindowDocument struct {
	UsedPercent float64   `json:"used_percent"`
	ResetsAt    time.Time `json:"resets_at"`
}

func (f LimitsFile) Load() (domain.UsageLimits, error) {
	file, err := os.Open(f.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return domain.UsageLimits{}, nil
	}
	if err != nil {
		return domain.UsageLimits{}, fmt.Errorf("open limits file: %w", err)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxLimitsBytes))
	if err != nil {
		return domain.UsageLimits{}, fmt.Errorf("read limits file: %w", err)
	}
	var document limitsDocument
	if err := json.Unmarshal(data, &document); err != nil {
		return domain.UsageLimits{}, fmt.Errorf("%w: %w", application.ErrCorruptLimits, err)
	}
	return domain.UsageLimits{FiveHour: document.FiveHour.toDomain(), SevenDay: document.SevenDay.toDomain()}, nil
}

func (f LimitsFile) Update(merge func(saved domain.UsageLimits) domain.UsageLimits) error {
	unlock, err := f.lock()
	if err != nil {
		return err
	}
	defer unlock()
	saved, err := f.Load()
	if errors.Is(err, application.ErrCorruptLimits) {
		saved, err = domain.UsageLimits{}, nil
	}
	if err != nil {
		return err
	}
	return f.Save(merge(saved))
}

func (f LimitsFile) lock() (func(), error) {
	if err := os.MkdirAll(filepath.Dir(f.Path), limitsDirMode); err != nil {
		return nil, fmt.Errorf("create limits folder: %w", err)
	}
	file, err := os.OpenFile(f.Path+limitsLockSuffix, os.O_CREATE|os.O_RDWR, privateFileMode)
	if err != nil {
		return nil, fmt.Errorf("open limits lock: %w", err)
	}
	deadline := time.Now().Add(limitsLockWait)
	for {
		err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() {
				_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
				file.Close()
			}, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			file.Close()
			return nil, fmt.Errorf("lock limits file: %w", err)
		}
		if time.Now().After(deadline) {
			file.Close()
			return nil, application.ErrLimitsBusy
		}
		time.Sleep(limitsLockPoll)
	}
}

// Save renames a finished temp file, because several sessions write while the dashboard reads.
func (f LimitsFile) Save(limits domain.UsageLimits) error {
	data, err := json.Marshal(limitsDocument{FiveHour: windowDocument(limits.FiveHour), SevenDay: windowDocument(limits.SevenDay)})
	if err != nil {
		return fmt.Errorf("encode limits: %w", err)
	}
	return replaceFile(f.Path, limitsTempNames, data)
}

func replaceFile(path, tempNames string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, limitsDirMode); err != nil {
		return fmt.Errorf("create folder: %w", err)
	}
	temp, err := os.CreateTemp(dir, tempNames)
	if err != nil {
		return fmt.Errorf("create file: %w", err)
	}
	defer os.Remove(temp.Name())
	_, writeErr := temp.Write(data)
	if closeErr := temp.Close(); writeErr == nil {
		writeErr = closeErr
	}
	if writeErr != nil {
		return fmt.Errorf("write file: %w", writeErr)
	}
	if err := os.Rename(temp.Name(), path); err != nil {
		return fmt.Errorf("replace file: %w", err)
	}
	return nil
}

func (d *limitWindowDocument) toDomain() *domain.LimitWindow {
	if d == nil {
		return nil
	}
	return &domain.LimitWindow{UsedPercent: d.UsedPercent, ResetsAt: d.ResetsAt}
}

func windowDocument(window *domain.LimitWindow) *limitWindowDocument {
	if window == nil {
		return nil
	}
	return &limitWindowDocument{UsedPercent: window.UsedPercent, ResetsAt: window.ResetsAt}
}

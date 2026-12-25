package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/dinhson22121/qworkflows/internal/companion/domain"
)

type FileLedger struct {
	path string
}

type ledgerRecord struct {
	Day  string `json:"day"`
	Used int64  `json:"used"`
}

func NewFileLedger(path string) *FileLedger {
	return &FileLedger{path: path}
}

func (l *FileLedger) Load(context.Context) (domain.LedgerState, error) {
	if err := rejectSymlink(l.path); err != nil {
		return domain.LedgerState{}, err
	}
	raw, err := os.ReadFile(l.path)
	if errors.Is(err, os.ErrNotExist) {
		return domain.LedgerState{}, nil
	}
	if err != nil {
		return domain.LedgerState{}, err
	}
	var record ledgerRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		return domain.LedgerState{}, fmt.Errorf("parse %s: %w", l.path, err)
	}
	return domain.LedgerState{Day: record.Day, Used: record.Used}, nil
}

func (l *FileLedger) Save(_ context.Context, state domain.LedgerState) error {
	raw, err := json.Marshal(ledgerRecord{Day: state.Day, Used: state.Used})
	if err != nil {
		return err
	}
	return writePrivate(l.path, raw)
}

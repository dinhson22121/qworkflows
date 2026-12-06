package application_test

import (
	"context"
	"errors"
	"time"

	"github.com/dinhson22121/qworkflows/internal/qgateruns/domain"
)

var (
	errListFailed   = errors.New("list failed")
	errDetailFailed = errors.New("detail failed")
	baseTime        = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
)

type fakeSource struct {
	runs        []domain.Run
	listErr     error
	details     map[int64]domain.Detail
	detailErrs  map[int64]error
	detailCalls map[int64]int
}

func newFakeSource(runs ...domain.Run) *fakeSource {
	return &fakeSource{
		runs:        runs,
		details:     map[int64]domain.Detail{},
		detailErrs:  map[int64]error{},
		detailCalls: map[int64]int{},
	}
}

func (f *fakeSource) ListRuns(_ context.Context) ([]domain.Run, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.runs, nil
}

func (f *fakeSource) GetDetail(_ context.Context, id int64) (domain.Detail, error) {
	f.detailCalls[id]++
	if err, ok := f.detailErrs[id]; ok {
		return domain.Detail{}, err
	}
	detail, ok := f.details[id]
	if !ok {
		return domain.Detail{}, errDetailFailed
	}
	return detail, nil
}

func (f *fakeSource) totalDetailCalls() int {
	total := 0
	for _, n := range f.detailCalls {
		total += n
	}
	return total
}

func boolPtr(value bool) *bool {
	return &value
}

func syntheticRun(id int64, status string, createdAt time.Time) domain.Run {
	return domain.Run{
		ID:        id,
		RepoName:  "sample-repo",
		Branch:    "PROJ-1-sample",
		TicketKey: "PROJ-1",
		Commit:    "abc1234",
		Status:    status,
		CreatedAt: createdAt,
	}
}

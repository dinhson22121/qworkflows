package application

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/dinhson22121/qworkflows/internal/qgateruns/domain"
)

const defaultMaxDetails = 10

type RefreshRuns struct {
	RunSource  RunSource
	Store      *Store
	Clock      func() time.Time
	MaxDetails int

	mu      sync.Mutex
	details map[int64]domain.Detail
}

func (r *RefreshRuns) Execute(ctx context.Context) {
	r.mu.Lock()
	defer r.mu.Unlock()

	runs, err := r.RunSource.ListRuns(ctx)
	if err != nil {
		r.Store.markDisconnected()
		return
	}

	sorted := newestFirst(runs)
	fetched := r.fetchDetails(ctx, sorted[:min(len(sorted), r.maxDetails())])
	r.Store.set(Snapshot{
		Items:     buildItems(sorted, fetched),
		Connected: true,
		UpdatedAt: r.now(),
	})
}

func (r *RefreshRuns) fetchDetails(ctx context.Context, runs []domain.Run) map[int64]domain.Detail {
	fetched := make(map[int64]domain.Detail, len(runs))
	cache := make(map[int64]domain.Detail, len(runs))
	for _, run := range runs {
		detail, ok := r.detailFor(ctx, run.ID)
		if !ok {
			continue
		}
		fetched[run.ID] = detail
		if domain.IsFinalStatus(run.Status) {
			cache[run.ID] = detail
		}
	}
	r.details = cache
	return fetched
}

func (r *RefreshRuns) detailFor(ctx context.Context, id int64) (domain.Detail, bool) {
	if cached, ok := r.details[id]; ok {
		return cached, true
	}
	detail, err := r.RunSource.GetDetail(ctx, id)
	if err != nil {
		return domain.Detail{}, false
	}
	return detail, true
}

func (r *RefreshRuns) maxDetails() int {
	if r.MaxDetails > 0 {
		return r.MaxDetails
	}
	return defaultMaxDetails
}

func (r *RefreshRuns) now() time.Time {
	if r.Clock != nil {
		return r.Clock()
	}
	return time.Now()
}

func newestFirst(runs []domain.Run) []domain.Run {
	sorted := slices.Clone(runs)
	slices.SortStableFunc(sorted, func(a, b domain.Run) int {
		return b.CreatedAt.Compare(a.CreatedAt)
	})
	return sorted
}

func buildItems(runs []domain.Run, fetched map[int64]domain.Detail) []domain.WorkItem {
	items := make([]domain.WorkItem, 0, len(runs))
	for _, run := range runs {
		items = append(items, domain.MapRun(withGateOutcome(run, fetched[run.ID])))
	}
	return items
}

func withGateOutcome(run domain.Run, detail domain.Detail) domain.Run {
	if detail.GatePassed == nil {
		return run
	}
	run.Status = statusForGate(*detail.GatePassed)
	return run
}

func statusForGate(passed bool) string {
	if passed {
		return domain.StatusPassed
	}
	return domain.StatusFailed
}

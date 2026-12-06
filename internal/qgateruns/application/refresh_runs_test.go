package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/qgateruns/application"
	"github.com/dinhson22121/qworkflows/internal/qgateruns/domain"
)

const (
	testMaxDetails     = 2
	testRunCount       = 4
	testRefreshRounds  = 3
	testExpectedWindow = 2
)

func newRefresh(source application.RunSource, store *application.Store) *application.RefreshRuns {
	return &application.RefreshRuns{
		RunSource:  source,
		Store:      store,
		Clock:      func() time.Time { return baseTime },
		MaxDetails: testMaxDetails,
	}
}

func TestRefreshRunsMapsRunsNewestFirstAndMarksConnected(t *testing.T) {
	source := newFakeSource(
		syntheticRun(1, domain.StatusPassed, baseTime.Add(-2*time.Hour)),
		syntheticRun(2, domain.StatusError, baseTime),
		syntheticRun(3, "running", baseTime.Add(-time.Hour)),
	)
	store := &application.Store{}

	newRefresh(source, store).Execute(context.Background())

	snapshot := store.Get()
	if !snapshot.Connected {
		t.Fatal("Connected = false, want true")
	}
	if !snapshot.UpdatedAt.Equal(baseTime) {
		t.Errorf("UpdatedAt = %v, want %v", snapshot.UpdatedAt, baseTime)
	}
	gotIDs := make([]int64, len(snapshot.Items))
	for i, item := range snapshot.Items {
		gotIDs[i] = item.ID
	}
	wantIDs := []int64{2, 3, 1}
	for i := range wantIDs {
		if gotIDs[i] != wantIDs[i] {
			t.Fatalf("item order = %v, want %v", gotIDs, wantIDs)
		}
	}
}

func TestRefreshRunsKeepsPreviousItemsWhenListFails(t *testing.T) {
	source := newFakeSource(syntheticRun(1, domain.StatusPassed, baseTime))
	store := &application.Store{}
	refresh := newRefresh(source, store)
	refresh.Execute(context.Background())
	source.listErr = errListFailed

	refresh.Execute(context.Background())

	snapshot := store.Get()
	if snapshot.Connected {
		t.Error("Connected = true, want false after list failure")
	}
	if len(snapshot.Items) != 1 || snapshot.Items[0].ID != 1 {
		t.Errorf("Items = %+v, want previous item kept", snapshot.Items)
	}
}

func TestRefreshRunsDoesNotPanicWhenListFailsOnFirstRun(t *testing.T) {
	source := newFakeSource()
	source.listErr = errListFailed
	store := &application.Store{}

	newRefresh(source, store).Execute(context.Background())

	snapshot := store.Get()
	if snapshot.Connected || len(snapshot.Items) != 0 {
		t.Errorf("snapshot = %+v, want disconnected and empty", snapshot)
	}
}

func TestRefreshRunsFetchesDetailOnlyForNewestMaxDetailsRuns(t *testing.T) {
	source := newFakeSource()
	for i := range testRunCount {
		id := int64(i + 1)
		source.runs = append(source.runs, syntheticRun(id, "running", baseTime.Add(time.Duration(i)*time.Minute)))
	}
	store := &application.Store{}

	newRefresh(source, store).Execute(context.Background())

	if got := source.totalDetailCalls(); got != testExpectedWindow {
		t.Errorf("detail calls = %d, want %d", got, testExpectedWindow)
	}
	if source.detailCalls[4] != 1 || source.detailCalls[3] != 1 {
		t.Errorf("detail calls by id = %v, want newest two fetched", source.detailCalls)
	}
}

func TestRefreshRunsCachesDetailsOfFinalRunsAcrossRefreshes(t *testing.T) {
	source := newFakeSource(syntheticRun(1, domain.StatusPassed, baseTime))
	source.details[1] = domain.Detail{Run: source.runs[0], GatePassed: boolPtr(true)}
	refresh := newRefresh(source, &application.Store{})

	for range testRefreshRounds {
		refresh.Execute(context.Background())
	}

	if source.detailCalls[1] != 1 {
		t.Errorf("detail calls for final run = %d, want 1", source.detailCalls[1])
	}
}

func TestRefreshRunsRefetchesDetailsOfInProgressRuns(t *testing.T) {
	source := newFakeSource(syntheticRun(1, "running", baseTime))
	source.details[1] = domain.Detail{Run: source.runs[0]}
	refresh := newRefresh(source, &application.Store{})

	for range testRefreshRounds {
		refresh.Execute(context.Background())
	}

	if source.detailCalls[1] != testRefreshRounds {
		t.Errorf("detail calls for in-progress run = %d, want %d", source.detailCalls[1], testRefreshRounds)
	}
}

func TestRefreshRunsIgnoresDetailErrorForThatRun(t *testing.T) {
	source := newFakeSource(
		syntheticRun(1, domain.StatusFailed, baseTime),
		syntheticRun(2, domain.StatusPassed, baseTime.Add(-time.Minute)),
	)
	source.detailErrs[1] = errDetailFailed
	source.details[2] = domain.Detail{Run: source.runs[1], GatePassed: boolPtr(true)}
	store := &application.Store{}

	newRefresh(source, store).Execute(context.Background())

	snapshot := store.Get()
	if !snapshot.Connected || len(snapshot.Items) != 2 {
		t.Fatalf("snapshot = %+v, want connected with two items", snapshot)
	}
	if snapshot.Items[0].Status != domain.StatusFailed || !snapshot.Items[0].Failed {
		t.Errorf("run without detail = %+v, want list status kept", snapshot.Items[0])
	}
	if snapshot.Items[1].Status != domain.StatusPassed {
		t.Errorf("run with detail status = %q, want passed", snapshot.Items[1].Status)
	}
}

func TestRefreshRunsOverridesStatusWithGatePassed(t *testing.T) {
	tests := []struct {
		name       string
		listStatus string
		gatePassed *bool
		wantStatus string
		wantFailed bool
	}{
		{
			name:       "gate failed overrides passed list status",
			listStatus: domain.StatusPassed,
			gatePassed: boolPtr(false),
			wantStatus: domain.StatusFailed,
			wantFailed: true,
		},
		{
			name:       "gate passed overrides failed list status",
			listStatus: domain.StatusFailed,
			gatePassed: boolPtr(true),
			wantStatus: domain.StatusPassed,
			wantFailed: false,
		},
		{
			name:       "missing gate keeps list status",
			listStatus: domain.StatusFailed,
			gatePassed: nil,
			wantStatus: domain.StatusFailed,
			wantFailed: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			run := syntheticRun(1, tt.listStatus, baseTime)
			source := newFakeSource(run)
			source.details[1] = domain.Detail{Run: run, GatePassed: tt.gatePassed}
			store := &application.Store{}

			newRefresh(source, store).Execute(context.Background())

			item := store.Get().Items[0]
			if item.Status != tt.wantStatus {
				t.Errorf("Status = %q, want %q", item.Status, tt.wantStatus)
			}
			if item.Failed != tt.wantFailed {
				t.Errorf("Failed = %v, want %v", item.Failed, tt.wantFailed)
			}
		})
	}
}

func TestRefreshRunsUsesDefaultMaxDetailsWhenUnset(t *testing.T) {
	const runCount = 12
	source := newFakeSource()
	for i := range runCount {
		source.runs = append(source.runs, syntheticRun(int64(i+1), "running", baseTime.Add(time.Duration(i)*time.Minute)))
	}
	refresh := &application.RefreshRuns{RunSource: source, Store: &application.Store{}}

	refresh.Execute(context.Background())

	if got := source.totalDetailCalls(); got != 10 {
		t.Errorf("detail calls = %d, want 10 (default window)", got)
	}
}

func TestRefreshRunsUsesTimeNowWhenClockUnset(t *testing.T) {
	source := newFakeSource(syntheticRun(1, "running", baseTime))
	store := &application.Store{}
	refresh := &application.RefreshRuns{RunSource: source, Store: store}

	before := time.Now()
	refresh.Execute(context.Background())

	if store.Get().UpdatedAt.Before(before) {
		t.Errorf("UpdatedAt = %v, want a time not before %v", store.Get().UpdatedAt, before)
	}
}

func TestListWorkItemsReturnsStoreSnapshot(t *testing.T) {
	source := newFakeSource(syntheticRun(1, domain.StatusPassed, baseTime))
	store := &application.Store{}
	newRefresh(source, store).Execute(context.Background())

	snapshot := application.ListWorkItems{Store: store}.Execute()

	if !snapshot.Connected || len(snapshot.Items) != 1 || snapshot.Items[0].ID != 1 {
		t.Errorf("snapshot = %+v, want the refreshed item", snapshot)
	}
}

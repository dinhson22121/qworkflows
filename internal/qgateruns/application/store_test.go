package application_test

import (
	"testing"

	"github.com/dinhson22121/qworkflows/internal/qgateruns/application"
	"github.com/dinhson22121/qworkflows/internal/qgateruns/domain"
)

func TestStoreGetReturnsIndependentCopy(t *testing.T) {
	source := newFakeSource(syntheticRun(1, domain.StatusPassed, baseTime))
	store := &application.Store{}
	newRefresh(source, store).Execute(t.Context())

	first := store.Get()
	first.Items[0].Steps[0].State = domain.StateTodo
	first.Items[0].Title = "mutated"

	second := store.Get()
	if second.Items[0].Steps[0].State != domain.StateDone {
		t.Errorf("stored step state changed through returned copy: %v", second.Items[0].Steps[0].State)
	}
	if second.Items[0].Title == "mutated" {
		t.Error("stored title changed through returned copy")
	}
}

func TestStoreZeroValueReturnsEmptyDisconnectedSnapshot(t *testing.T) {
	store := &application.Store{}

	snapshot := store.Get()

	if snapshot.Connected || len(snapshot.Items) != 0 {
		t.Errorf("zero store snapshot = %+v, want empty and disconnected", snapshot)
	}
}

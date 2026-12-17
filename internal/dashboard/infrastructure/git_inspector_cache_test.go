package infrastructure

import (
	"context"
	"reflect"
	"testing"
	"time"
)

func TestInspectCachesResultsUntilTTLExpires(t *testing.T) {
	runner := &fakeRunner{responses: map[string]scriptedResponse{
		revParseCommand:       {out: []byte(gitMainOutput)},
		prCommand(testBranch): {out: []byte(openPROutput)},
	}}
	clock := &fakeClock{now: time.Date(2026, time.December, 6, 9, 0, 0, 0, time.UTC)}
	inspector := newInspector(runner, alwaysGh, clock)
	dir := t.TempDir()

	first := inspector.Inspect(context.Background(), dir, testBranch)
	clock.now = clock.now.Add(testTTL - time.Second)
	second := inspector.Inspect(context.Background(), dir, testBranch)
	clock.now = clock.now.Add(time.Second)
	third := inspector.Inspect(context.Background(), dir, testBranch)

	if !reflect.DeepEqual(first, second) || !reflect.DeepEqual(first, third) {
		t.Errorf("cached statuses differ: %+v %+v %+v", first, second, third)
	}
	if got := runner.callsContaining(revParseCommand); got != 2 {
		t.Errorf("rev-parse calls = %d, want 2 (one fill, one after expiry)", got)
	}
}

func TestInspectCacheKeysSeparateBranchesAndDirectories(t *testing.T) {
	runner := &fakeRunner{responses: map[string]scriptedResponse{revParseCommand: {out: []byte(gitMainOutput)}}}
	clock := &fakeClock{now: time.Date(2026, time.December, 6, 9, 0, 0, 0, time.UTC)}
	inspector := newInspector(runner, neverGh, clock)
	dir := t.TempDir()

	inspector.Inspect(context.Background(), dir, "TM-1-a")
	inspector.Inspect(context.Background(), dir, "TM-2-b")
	inspector.Inspect(context.Background(), t.TempDir(), "TM-1-a")

	if got := runner.callsContaining(revParseCommand); got != 3 {
		t.Errorf("rev-parse calls = %d, want 3", got)
	}
}

func TestInspectExpiredEntriesArePruned(t *testing.T) {
	runner := &fakeRunner{responses: map[string]scriptedResponse{revParseCommand: {out: []byte(gitMainOutput)}}}
	clock := &fakeClock{now: time.Date(2026, time.December, 6, 9, 0, 0, 0, time.UTC)}
	inspector := newInspector(runner, neverGh, clock)

	inspector.Inspect(context.Background(), t.TempDir(), "TM-1-a")
	clock.now = clock.now.Add(testTTL)
	inspector.Inspect(context.Background(), t.TempDir(), "TM-2-b")

	if len(inspector.statuses.entries) != 1 {
		t.Errorf("cache size = %d, want 1 after expiry prune", len(inspector.statuses.entries))
	}
}

func TestNewGitInspectorAppliesDefaults(t *testing.T) {
	inspector := NewGitInspector(&fakeRunner{}, nil, 0, nil)

	if inspector.statuses.ttl != defaultStatusTTL {
		t.Errorf("ttl = %v, want %v", inspector.statuses.ttl, defaultStatusTTL)
	}
	if inspector.statuses.clock == nil || inspector.ghAvailable == nil {
		t.Fatal("defaults not applied")
	}
	_ = inspector.ghAvailable()
}

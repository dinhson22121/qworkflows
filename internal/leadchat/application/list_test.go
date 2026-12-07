package application

import (
	"errors"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

func TestListLeadsNewestFirstWithSortedPendingIDs(t *testing.T) {
	h := newHarness(t)
	first := h.start()
	second := h.start()
	h.proc.emit(ProcessEvent{Kind: ProcInit})
	askBash(h, "b-req")
	askBash(h, "a-req")
	waitFor(t, "pending requests", func() bool { return len(h.infoOf(second.ID).PendingIDs) == 0 && h.infoOf(first.ID).ID != "" })

	infos := (ListLeads{Sessions: h.sessions}).Execute(testUser)

	if len(infos) != 2 || infos[0].ID != second.ID || infos[1].ID != first.ID {
		t.Fatalf("order = %+v", infos)
	}
}

func TestListLeadsPendingIDsSorted(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	askBash(h, "b-req")
	nextKind(t, sub.Live, domain.EventPermission)
	askBash(h, "a-req")
	nextKind(t, sub.Live, domain.EventPermission)

	got := (ListLeads{Sessions: h.sessions}).Execute(testUser)

	if len(got) != 1 || got[0].ID != info.ID || len(got[0].PendingIDs) != 2 || got[0].PendingIDs[0] != "a-req" || got[0].PendingIDs[1] != "b-req" {
		t.Fatalf("list = %+v", got)
	}
}

func TestListLeadsEmpty(t *testing.T) {
	h := newHarness(t)

	if got := (ListLeads{Sessions: h.sessions}).Execute(testUser); len(got) != 0 {
		t.Fatalf("list = %+v, want empty", got)
	}
}

func TestListAuditPassesClampedLimitToOwnerScan(t *testing.T) {
	h := newHarness(t)

	ListAudit{Sessions: h.sessions}.Execute(testUser, 3)

	if h.audit.recentLimit != 3 {
		t.Fatalf("RecentFor limit = %d, want 3", h.audit.recentLimit)
	}
}

func TestListAuditClampsReturnedCount(t *testing.T) {
	tests := []struct {
		name  string
		limit int
		want  int
	}{
		{"zero clamped to one", 0, 1},
		{"negative clamped to one", -5, 1},
		{"within range", 25, 25},
		{"over max clamped", 999, 200},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			for range 250 {
				h.audit.entries = append(h.audit.entries, domain.AuditEntry{User: testUser})
			}

			got := ListAudit{Sessions: h.sessions}.Execute(testUser, tc.limit).Entries

			if len(got) != tc.want {
				t.Fatalf("len = %d, want %d", len(got), tc.want)
			}
		})
	}
}

func TestListAuditReturnsRecordedEntries(t *testing.T) {
	h := newHarness(t)
	h.startAndInit()
	autoAllowRead(h, "r1")
	waitFor(t, "audit entry", func() bool { return len(h.audit.snapshot()) == 1 })

	entries := ListAudit{Sessions: h.sessions}.Execute(testUser, 10).Entries

	if len(entries) != 1 || entries[0].User != testUser {
		t.Fatalf("entries = %+v", entries)
	}
}

func TestListAuditReadErrorReturnsEmptySlice(t *testing.T) {
	h := newHarness(t)
	h.audit.recentErr = errors.New("disk gone")

	page := ListAudit{Sessions: h.sessions}.Execute(testUser, 10)

	if page.Entries == nil || len(page.Entries) != 0 || !page.Partial {
		t.Fatalf("page = %#v, want empty non-nil and partial", page)
	}
}

func TestListAuditPropagatesPartialFlag(t *testing.T) {
	for _, partial := range []bool{true, false} {
		h := newHarness(t)
		h.audit.partial = partial

		page := ListAudit{Sessions: h.sessions}.Execute(testUser, 10)

		if page.Partial != partial {
			t.Fatalf("Partial = %v, want %v", page.Partial, partial)
		}
	}
}

func TestListProjectsReturnsCatalogAndModels(t *testing.T) {
	h := newHarness(t)

	projects, models := ListProjects{Sessions: h.sessions}.Execute()

	if len(projects) != 1 || projects[0].Name != testProject || projects[0].Dir != h.projectDir {
		t.Fatalf("projects = %+v", projects)
	}
	if len(models) != len(AllowedModels) || models[0] != AllowedModels[0] {
		t.Fatalf("models = %v", models)
	}
	models[0] = "mutated"
	if AllowedModels[0] == "mutated" {
		t.Fatal("caller mutated package model list")
	}
}

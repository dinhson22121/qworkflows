package application

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

const otherUser = "bob@example.com"

func TestNonOwnerCannotReachLead(t *testing.T) {
	h := newHarness(t)
	info, _ := h.startAndInit()

	tests := []struct {
		name string
		call func() error
	}{
		{"send", func() error { return SendMessage{Sessions: h.sessions}.Execute(otherUser, info.ID, "hi") }},
		{"decide", func() error { return DecidePermission{Sessions: h.sessions}.Execute(otherUser, info.ID, "r1", true) }},
		{"stop", func() error { return StopLead{Sessions: h.sessions}.Execute(otherUser, info.ID) }},
		{"subscribe", func() error {
			_, err := SubscribeLead{Sessions: h.sessions}.Execute(otherUser, info.ID, 0)
			return err
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.call(); !errors.Is(err, ErrNotFound) {
				t.Fatalf("err = %v, want ErrNotFound", err)
			}
		})
	}
	if state := h.infoOf(info.ID).State; state == domain.StateStopped {
		t.Fatalf("non-owner stopped the lead, state = %s", state)
	}
}

func TestOwnerMatchesCaseInsensitively(t *testing.T) {
	h := newHarness(t)
	info := h.start()

	_, err := SubscribeLead{Sessions: h.sessions}.Execute(strings.ToUpper(testUser), info.ID, 0)

	if err != nil {
		t.Fatalf("SubscribeLead() = %v, want owner access", err)
	}
}

func TestListLeadsShowsOnlyCallersLeads(t *testing.T) {
	h := newHarness(t)
	info := h.start()

	if got := (ListLeads{Sessions: h.sessions}).Execute(otherUser); len(got) != 0 {
		t.Fatalf("other user sees %+v", got)
	}
	if got := (ListLeads{Sessions: h.sessions}).Execute(testUser); len(got) != 1 || got[0].ID != info.ID {
		t.Fatalf("owner sees %+v", got)
	}
}

func TestStartLeadRejectsBlankUser(t *testing.T) {
	h := newHarness(t)

	_, err := StartLead{Sessions: h.sessions}.Execute(context.Background(), "", testProject, testModel)

	if !errors.Is(err, ErrUserRequired) {
		t.Fatalf("err = %v, want ErrUserRequired", err)
	}
}

func TestListAuditReturnsOnlyCallersEntries(t *testing.T) {
	h := newHarness(t)
	h.audit.entries = []domain.AuditEntry{
		{User: otherUser, Tool: "Bash"},
		{User: testUser, Tool: "Read"},
		{User: otherUser, Tool: "Write"},
	}

	got := ListAudit{Sessions: h.sessions}.Execute(testUser, 10).Entries

	if len(got) != 1 || got[0].Tool != "Read" {
		t.Fatalf("entries = %+v", got)
	}
}

func TestListAuditKeepsNewestOwnedWhenOthersDominate(t *testing.T) {
	h := newHarness(t)
	h.audit.entries = []domain.AuditEntry{{User: testUser, Tool: "oldest"}}
	for range 50 {
		h.audit.entries = append(h.audit.entries, domain.AuditEntry{User: otherUser})
	}
	h.audit.entries = append(h.audit.entries, domain.AuditEntry{User: testUser, Tool: "newest"})

	got := ListAudit{Sessions: h.sessions}.Execute(testUser, 1).Entries

	if len(got) != 1 || got[0].Tool != "newest" {
		t.Fatalf("entries = %+v, want newest owned entry", got)
	}
}

func TestListAuditFindsOwnerEntriesBehindManyNewerOtherEntries(t *testing.T) {
	h := newHarness(t)
	h.audit.entries = []domain.AuditEntry{{User: testUser, Tool: "first"}, {User: testUser, Tool: "second"}}
	for range 500 {
		h.audit.entries = append(h.audit.entries, domain.AuditEntry{User: otherUser})
	}

	got := ListAudit{Sessions: h.sessions}.Execute(testUser, 10).Entries

	if len(got) != 2 || got[0].Tool != "second" || got[1].Tool != "first" {
		t.Fatalf("entries = %+v, want owner entries newest first", got)
	}
}

func TestPolicyAutoDecisionsAuditedToOwner(t *testing.T) {
	h := newHarness(t)
	h.startAndInit()

	h.proc.emit(ProcessEvent{Kind: ProcPermissionRequest, RequestID: "w1", ToolName: "Write", ToolUseID: "tu-w1", Input: map[string]any{"file_path": "/etc/passwd"}})
	autoAllowRead(h, "r1")
	waitFor(t, "policy audits", func() bool { return len(h.audit.snapshot()) == 2 })

	for _, entry := range h.audit.snapshot() {
		if entry.User != testUser || entry.By != byPolicy {
			t.Fatalf("audit entry = %+v, want owner and policy", entry)
		}
	}
}

func TestStopAllAuditsCancelledPendingToOwner(t *testing.T) {
	h := newHarness(t)
	_, sub := h.startAndInit()
	askBash(h, "b1")
	nextKind(t, sub.Live, domain.EventPermission)

	h.sessions.StopAll()

	entries := h.audit.snapshot()
	if len(entries) != 1 || entries[0].User != testUser || entries[0].By != bySystem || entries[0].Outcome != domain.AuditCancelled {
		t.Fatalf("entries = %+v", entries)
	}
}

package application

import (
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

func TestMixedCaseStarterOwnsLeadUnderNormalisedEmail(t *testing.T) {
	h := newHarness(t)
	info, err := StartLead{Sessions: h.sessions}.Execute(t.Context(), strings.ToUpper(testUser), testProject, testModel)
	if err != nil {
		t.Fatalf("StartLead: %v", err)
	}

	if got := (ListLeads{Sessions: h.sessions}).Execute(strings.ToTitle(testUser)); len(got) != 1 || got[0].ID != info.ID {
		t.Fatalf("ListLeads = %+v, want the starter's lead", got)
	}
}

func TestDecisionAuditRecordsNormalisedUser(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	askBash(h, "r1")
	nextKind(t, sub.Live, domain.EventPermission)

	err := DecidePermission{Sessions: h.sessions}.Execute(strings.ToUpper(testUser), info.ID, "r1", true)
	if err != nil {
		t.Fatalf("DecidePermission: %v", err)
	}
	if entry := h.audit.snapshot()[0]; entry.User != testUser {
		t.Fatalf("audit user = %q, want %q", entry.User, testUser)
	}
}

func TestListAuditMatchesLegacyMixedCaseEntries(t *testing.T) {
	h := newHarness(t)
	legacy := domain.AuditEntry{User: strings.ToUpper(testUser), SessionID: "old", Outcome: domain.AuditAllow}
	if err := h.audit.Append(legacy); err != nil {
		t.Fatalf("Append: %v", err)
	}
	if err := h.audit.Append(domain.AuditEntry{User: otherUser, SessionID: "other"}); err != nil {
		t.Fatalf("Append: %v", err)
	}

	page := ListAudit{Sessions: h.sessions}.Execute(testUser, 10)

	if len(page.Entries) != 1 || page.Entries[0].SessionID != "old" {
		t.Fatalf("entries = %+v, want only the legacy owner entry", page.Entries)
	}
}

func TestSameUserRejectsEmptyUser(t *testing.T) {
	if sameUser("", "") {
		t.Fatal("sameUser(empty, empty) = true, want false")
	}
}

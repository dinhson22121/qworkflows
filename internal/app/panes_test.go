package app

import (
	"context"
	"errors"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
	leadchatdomain "github.com/dinhson22121/qworkflows/internal/leadchat/domain"
	panesapp "github.com/dinhson22121/qworkflows/internal/panes/application"
	panesdomain "github.com/dinhson22121/qworkflows/internal/panes/domain"
)

type fixedAgents []agentsapp.Summary

func (f fixedAgents) Execute(time.Time) []agentsapp.Summary { return f }

type recordingLocator struct {
	calls int
}

func (r *recordingLocator) Find(context.Context, string) (panesdomain.Target, error) {
	r.calls++
	return panesdomain.Target{Name: "claude-pro"}, nil
}

type recordingAudit struct {
	entries []leadchatdomain.AuditEntry
	err     error
}

func (r *recordingAudit) Append(entry leadchatdomain.AuditEntry) error {
	if r.err != nil {
		return r.err
	}
	r.entries = append(r.entries, entry)
	return nil
}

func TestHostLeadGateOnlyLooksUpHostLeads(t *testing.T) {
	agents := fixedAgents{
		{ID: "host-lead", Kind: string(agentsdomain.KindLead), Sandbox: hostSource},
		{ID: "sandbox-lead", Kind: string(agentsdomain.KindLead), Sandbox: "box"},
		{ID: "subagent", Kind: string(agentsdomain.KindSubagent), Sandbox: hostSource},
	}
	for id, want := range map[string]bool{"host-lead": true, "sandbox-lead": false, "subagent": false, "missing": false} {
		inner := &recordingLocator{}
		_, err := hostLeadLocator{agents: agents, inner: inner}.Find(context.Background(), id)
		if (err == nil) != want {
			t.Errorf("Find(%q) err = %v, want reachable %v", id, err, want)
		}
		if want != (inner.calls == 1) {
			t.Errorf("Find(%q) inner calls = %d", id, inner.calls)
		}
		if !want && !errors.Is(err, panesapp.ErrNotFound) {
			t.Errorf("Find(%q) err = %v, want ErrNotFound", id, err)
		}
	}
}

func TestUnreachableLocatorNeverFindsAPane(t *testing.T) {
	if _, err := (unreachableLocator{}).Find(context.Background(), "any"); !errors.Is(err, panesapp.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestPaneJournalWritesTheLeadchatAuditShape(t *testing.T) {
	audit := &recordingAudit{}
	at := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
	journal := paneJournal{audit: audit, now: func() time.Time { return at }}

	err := journal.Record(panesapp.Input{User: "me@x", SessionID: "s1", Pane: "claude-pro", Summary: "hi", Outcome: panesapp.OutcomeSent})
	if err != nil {
		t.Fatal(err)
	}
	want := leadchatdomain.AuditEntry{At: at, User: "me@x", SessionID: "s1", Project: "claude-pro", Tool: "tmux", Summary: "hi", Outcome: leadchatdomain.AuditAllow, By: "user"}
	if len(audit.entries) != 1 || audit.entries[0] != want {
		t.Fatalf("entry = %+v", audit.entries)
	}
}

func TestPaneJournalOutcomes(t *testing.T) {
	cases := map[panesapp.Outcome]leadchatdomain.AuditOutcome{
		panesapp.OutcomeSent:      leadchatdomain.AuditAllow,
		panesapp.OutcomeAnswered:  leadchatdomain.AuditAnswered,
		panesapp.OutcomeCancelled: leadchatdomain.AuditCancelled,
		panesapp.OutcomeFailed:    leadchatdomain.AuditDeliveryFailed,
	}
	for outcome, want := range cases {
		if got := auditOutcomeOf(outcome); got != want {
			t.Errorf("auditOutcomeOf(%q) = %q, want %q", outcome, got, want)
		}
	}
}

func TestPaneJournalReportsAuditFailure(t *testing.T) {
	journal := paneJournal{audit: &recordingAudit{err: errors.New("disk")}, now: time.Now}
	if err := journal.Record(panesapp.Input{}); err == nil {
		t.Fatal("audit failure must reach the use case so nothing is sent")
	}
}

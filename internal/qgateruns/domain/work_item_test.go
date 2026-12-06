package domain_test

import (
	"testing"

	"github.com/dinhson22121/qworkflows/internal/qgateruns/domain"
)

func TestMapRunKeyUsesTicketKeyWhenPresent(t *testing.T) {
	item := domain.MapRun(domain.Run{ID: sampleRunID, TicketKey: sampleTicket})

	if item.Key != sampleTicket {
		t.Errorf("Key = %q, want %q", item.Key, sampleTicket)
	}
}

func TestMapRunKeyFallsBackToRunIDWhenTicketKeyEmpty(t *testing.T) {
	item := domain.MapRun(domain.Run{ID: sampleRunID})

	if item.Key != "qgate #61" {
		t.Errorf("Key = %q, want %q", item.Key, "qgate #61")
	}
}

func TestMapRunTitleIncludesTicketKeyAndCommit(t *testing.T) {
	item := domain.MapRun(domain.Run{TicketKey: sampleTicket, Commit: sampleCommit})

	if item.Title != "Chấm TM-17 · commit 1d0ff14" {
		t.Errorf("Title = %q", item.Title)
	}
}

func TestMapRunTitleFallsBackToRepoWhenTicketKeyEmpty(t *testing.T) {
	item := domain.MapRun(domain.Run{RepoName: sampleRepo, Commit: sampleCommit})

	if item.Title != "Chấm thiepmoi · commit 1d0ff14" {
		t.Errorf("Title = %q", item.Title)
	}
}

func TestMapRunTitleOmitsCommitWhenCommitEmpty(t *testing.T) {
	item := domain.MapRun(domain.Run{TicketKey: sampleTicket})

	if item.Title != "Chấm TM-17" {
		t.Errorf("Title = %q", item.Title)
	}
}

func TestIsFinalStatusReportsOnlyTerminalStatuses(t *testing.T) {
	tests := []struct {
		status string
		want   bool
	}{
		{status: domain.StatusPassed, want: true},
		{status: domain.StatusFailed, want: true},
		{status: domain.StatusError, want: true},
		{status: "running", want: false},
		{status: "", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.status, func(t *testing.T) {
			if got := domain.IsFinalStatus(tt.status); got != tt.want {
				t.Errorf("IsFinalStatus(%q) = %v, want %v", tt.status, got, tt.want)
			}
		})
	}
}

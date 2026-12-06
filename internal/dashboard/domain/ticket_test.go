package domain_test

import (
	"testing"

	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

func TestTicketKeyExtractsFirstTicketUppercased(t *testing.T) {
	tests := []struct {
		name   string
		branch string
		want   string
	}{
		{name: "leading ticket with suffix", branch: "TM-17-live-preview", want: "TM-17"},
		{name: "lowercase ticket is uppercased", branch: "tm-17-x", want: "TM-17"},
		{name: "ticket after a prefix segment", branch: "feature/AB-9-login", want: "AB-9"},
		{name: "slash prefixed ticket", branch: "feat/QES-6-x", want: "QES-6"},
		{name: "plain ticket branch", branch: "QES-6-overview", want: "QES-6"},
		{name: "word inside a branch is not a ticket", branch: "live-preview-2", want: ""},
		{name: "fix prefix is not a ticket", branch: "fix-login-123", want: ""},
		{name: "version segment is not a ticket", branch: "feature-v2-1", want: ""},
		{name: "digits glued to letters after key", branch: "TM-17abc", want: ""},
		{name: "ticket as whole branch", branch: "TM-17", want: "TM-17"},
		{name: "project key too long", branch: "ABCDEFGHIJK-1", want: ""},
		{name: "first match wins", branch: "TM-1-and-TM-2", want: "TM-1"},
		{name: "no ticket", branch: "main", want: ""},
		{name: "hyphen without digits", branch: "live-preview", want: ""},
		{name: "empty branch", branch: "", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := domain.TicketKey(tt.branch); got != tt.want {
				t.Errorf("TicketKey(%q) = %q, want %q", tt.branch, got, tt.want)
			}
		})
	}
}

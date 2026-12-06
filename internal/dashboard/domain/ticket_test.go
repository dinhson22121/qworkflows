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
		{name: "ticket after a prefix segment", branch: "feature/ab2-9-login", want: "AB2-9"},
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

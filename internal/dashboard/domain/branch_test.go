package domain_test

import (
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

func TestValidBranch(t *testing.T) {
	tests := []struct {
		name   string
		branch string
		want   bool
	}{
		{name: "plain ticket branch", branch: "TM-17-live-preview", want: true},
		{name: "nested with dots and underscores", branch: "feature/v1.2_fix", want: true},
		{name: "maximum length", branch: strings.Repeat("a", 200), want: true},
		{name: "empty", branch: "", want: false},
		{name: "over maximum length", branch: strings.Repeat("a", 201), want: false},
		{name: "leading dash is an option", branch: "--upload-pack=x", want: false},
		{name: "double dot", branch: "a..b", want: false},
		{name: "space", branch: "a b", want: false},
		{name: "shell metacharacter", branch: "a;rm", want: false},
		{name: "trailing newline", branch: "main\n", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := domain.ValidBranch(tt.branch); got != tt.want {
				t.Errorf("ValidBranch(%q) = %v, want %v", tt.branch, got, tt.want)
			}
		})
	}
}

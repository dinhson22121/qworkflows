package application

import (
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

func TestSummaryCarriesTheLastFailureTime(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)
	agent := domain.NewLead("session", "-tmp-demo")
	agent.LastFailureAt = at

	if got := Summarize(agent, at).LastFailureAt; !got.Equal(at) {
		t.Fatalf("LastFailureAt = %v, want %v", got, at)
	}
}

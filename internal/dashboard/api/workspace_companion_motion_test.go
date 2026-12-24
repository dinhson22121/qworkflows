package api

import (
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

func TestCompanionViewCarriesWorkAndFailureForTheMotions(t *testing.T) {
	at := time.UnixMilli(1_700_000_000_123)
	companion := application.Companion{State: application.CompanionBusy, Situation: application.SituationWorking, Work: "running", FailedAt: at}

	view := companionViewFor(testPage(t, i18n.EN), companion, ChatPanelResult{})

	if view.Work != "running" || view.FailedAt != "1700000000123" {
		t.Fatalf("Work = %q FailedAt = %q", view.Work, view.FailedAt)
	}
	if quiet := companionViewFor(testPage(t, i18n.EN), application.Companion{}, ChatPanelResult{}); quiet.FailedAt != "" {
		t.Fatalf("FailedAt without a failure = %q", quiet.FailedAt)
	}
}

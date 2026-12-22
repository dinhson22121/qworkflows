package application

import (
	"errors"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

func TestSendAfterAttachBeforeInitIsRejected(t *testing.T) {
	h := newHarness(t)
	info := h.start()

	err := (SendMessage{Sessions: h.sessions}).Execute(testUser, info.ID, "hi")

	if !errors.Is(err, ErrLeadNotReady) {
		t.Fatalf("SendMessage err = %v, want ErrLeadNotReady", err)
	}
	if sent := h.proc.sentTexts(); len(sent) != 0 {
		t.Fatalf("sent = %v, want nothing before init", sent)
	}
	if got := h.infoOf(info.ID).State; got != domain.StateStarting {
		t.Fatalf("state = %s, want starting", got)
	}
}

func TestInitDuringActiveTurnDoesNotClobberBusy(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	sendTurn(t, h, info.ID)
	nextKind(t, sub.Live, domain.EventUser)

	h.proc.emit(ProcessEvent{Kind: ProcInit, SessionID: "cli-2"})

	waitFor(t, "second session id", func() bool { return h.infoOf(info.ID).CLISessionID == "cli-2" })
	if got := countEvents(h.replayLen(info.ID), domain.EventStatus, "ready"); got != 1 {
		t.Fatalf("ready statuses = %d, want 1", got)
	}
	if got := h.infoOf(info.ID).State; got != domain.StateBusy {
		t.Fatalf("state = %s, want busy", got)
	}
}

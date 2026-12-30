package application

import (
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

func TestSendMessageValidation(t *testing.T) {
	tests := []struct {
		name string
		text string
		want error
	}{
		{"empty", "", ErrEmptyText},
		{"whitespace only", " \n\t ", ErrEmptyText},
		{"too long", strings.Repeat("x", MaxMessageRunes+1), ErrTextTooLong},
		{"too long multibyte", strings.Repeat("é", MaxMessageRunes+1), ErrTextTooLong},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			info := h.start()
			if err := (SendMessage{Sessions: h.sessions}).Execute(testUser, info.ID, tc.text); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestSendMessageAcceptsExactLimit(t *testing.T) {
	h := newHarness(t)
	info, _ := h.startAndInit()
	text := strings.Repeat("é", MaxMessageRunes)

	if err := (SendMessage{Sessions: h.sessions}).Execute(testUser, info.ID, text); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if got := h.proc.sentTexts(); len(got) != 1 || got[0] != text {
		t.Fatalf("sent = %d texts", len(got))
	}
}

func TestSendMessageUnknownSession(t *testing.T) {
	h := newHarness(t)

	if err := (SendMessage{Sessions: h.sessions}).Execute(testUser, "missing", "hi"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestSendMessageTrimsAndRecordsUserEventAndBusyState(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()

	if err := (SendMessage{Sessions: h.sessions}).Execute(testUser, info.ID, "  hello lead  "); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}

	if ev := nextKind(t, sub.Live, domain.EventUser); ev.Text != "hello lead" {
		t.Fatalf("user event = %+v", ev)
	}
	if got := h.proc.sentTexts(); len(got) != 1 || got[0] != "hello lead" {
		t.Fatalf("sent = %v", got)
	}
	if got := h.infoOf(info.ID).State; got != domain.StateBusy {
		t.Fatalf("state = %s, want busy", got)
	}
}

func TestSendMessageToStoppedSessionFails(t *testing.T) {
	h := newHarness(t)
	info := h.start()
	if err := (StopLead{Sessions: h.sessions}).Execute(testUser, info.ID); err != nil {
		t.Fatalf("StopLead: %v", err)
	}

	if err := (SendMessage{Sessions: h.sessions}).Execute(testUser, info.ID, "hi"); !errors.Is(err, ErrSessionStopped) {
		t.Fatalf("err = %v, want ErrSessionStopped", err)
	}
}

func TestSendMessageProcessFailureAppendsErrorAndIdles(t *testing.T) {
	h := newHarness(t)
	h.proc.sendErr = errFake
	info, _ := h.startAndInit()

	if err := (SendMessage{Sessions: h.sessions}).Execute(testUser, info.ID, "hi"); !errors.Is(err, errFake) {
		t.Fatalf("err = %v, want wrapped errFake", err)
	}

	var sawError bool
	for _, ev := range h.replayLen(info.ID) {
		sawError = sawError || (ev.Kind == domain.EventError && ev.Text == "failed to send message to lead process")
	}
	if !sawError {
		t.Fatal("send failure event not recorded")
	}
	if got := h.infoOf(info.ID).State; got != domain.StateIdle {
		t.Fatalf("state = %s, want idle", got)
	}
}

func mustSend(t *testing.T, h *harness, id, text string) {
	t.Helper()
	if err := (SendMessage{Sessions: h.sessions}).Execute(testUser, id, text); err != nil {
		t.Fatalf("SendMessage(%q): %v", text, err)
	}
}

func TestSendMessageWhileBusyReturnsErrLeadBusy(t *testing.T) {
	h := newHarness(t)
	info, _ := h.startAndInit()
	mustSend(t, h, info.ID, "first")

	if err := (SendMessage{Sessions: h.sessions}).Execute(testUser, info.ID, "second"); !errors.Is(err, ErrLeadBusy) {
		t.Fatalf("err = %v, want ErrLeadBusy", err)
	}
	if got := h.proc.sentTexts(); len(got) != 1 || got[0] != "first" {
		t.Fatalf("sent = %v, want only first message", got)
	}
	if got := h.infoOf(info.ID).State; got != domain.StateBusy {
		t.Fatalf("state = %s, want busy", got)
	}
}

func TestSendMessageWhilePermissionPendingReturnsErrLeadBusy(t *testing.T) {
	h := newHarness(t)
	info, _ := h.startAndInit()
	mustSend(t, h, info.ID, "first")
	h.proc.emit(ProcessEvent{Kind: ProcPermissionRequest, RequestID: "r-busy", ToolName: "mcp__x__y", ToolUseID: "tu-busy", Input: map[string]any{"query": "hello"}})
	waitFor(t, "waiting approval", func() bool {
		return h.infoOf(info.ID).State == domain.StateWaitingApproval
	})

	if err := (SendMessage{Sessions: h.sessions}).Execute(testUser, info.ID, "second"); !errors.Is(err, ErrLeadBusy) {
		t.Fatalf("err = %v, want ErrLeadBusy", err)
	}
}

func TestSendMessageConcurrentSendsAllowExactlyOne(t *testing.T) {
	h := newHarness(t)
	info, _ := h.startAndInit()
	const senders = 16
	start := make(chan struct{})
	outcomes := make(chan error, senders)
	var wg sync.WaitGroup
	for i := range senders {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			outcomes <- (SendMessage{Sessions: h.sessions}).Execute(testUser, info.ID, "hi "+strconv.Itoa(i))
		}()
	}
	close(start)
	wg.Wait()
	close(outcomes)

	var accepted, busy int
	for err := range outcomes {
		switch {
		case err == nil:
			accepted++
		case errors.Is(err, ErrLeadBusy):
			busy++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if accepted != 1 || busy != senders-1 {
		t.Fatalf("accepted = %d, busy = %d, want 1 and %d", accepted, busy, senders-1)
	}
	if got := len(h.proc.sentTexts()); got != 1 {
		t.Fatalf("process received %d messages, want 1", got)
	}
}

func TestStrayResultWhileIdleProducesNoTurnEnd(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()

	h.proc.emit(ProcessEvent{Kind: ProcResult})
	h.proc.emit(ProcessEvent{Kind: ProcAssistantText, Text: "marker"})

	if ev := nextEvent(t, sub.Live); ev.Kind != domain.EventAssistant {
		t.Fatalf("stray result produced event %s, want it ignored", ev.Kind)
	}
	if got := h.infoOf(info.ID).State; got != domain.StateBusy {
		t.Fatalf("state = %s, want busy: the lead's own text starts a turn", got)
	}
}

func TestSendMessageWorksAgainAfterResult(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	mustSend(t, h, info.ID, "first")
	nextKind(t, sub.Live, domain.EventUser)
	h.proc.emit(ProcessEvent{Kind: ProcResult})
	nextKind(t, sub.Live, domain.EventStatus)

	mustSend(t, h, info.ID, "second")

	if got := h.proc.sentTexts(); len(got) != 2 || got[1] != "second" {
		t.Fatalf("sent = %v, want both turns", got)
	}
}

func TestSecondResultAfterTurnEndIsIgnored(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	mustSend(t, h, info.ID, "first")
	nextKind(t, sub.Live, domain.EventUser)
	h.proc.emit(ProcessEvent{Kind: ProcResult})
	nextKind(t, sub.Live, domain.EventStatus)

	h.proc.emit(ProcessEvent{Kind: ProcResult})
	h.proc.emit(ProcessEvent{Kind: ProcAssistantText, Text: "marker"})

	if ev := nextEvent(t, sub.Live); ev.Kind != domain.EventAssistant {
		t.Fatalf("stale result produced event %s, want it ignored", ev.Kind)
	}
	if got := h.infoOf(info.ID).State; got != domain.StateBusy {
		t.Fatalf("state = %s, want busy: the lead's own text starts a turn", got)
	}
}

package application

import (
	"errors"
	"strings"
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

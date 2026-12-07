package application

import (
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

const maskedText = "[REDACTED]"

var probeValue = strings.Join([]string{"sk", "live", strings.Repeat("Z", 16)}, "-")

func maskProbe(text string) string {
	return strings.ReplaceAll(text, probeValue, maskedText)
}

func deltaEvents(events []domain.ChatEvent) []domain.ChatEvent {
	var deltas []domain.ChatEvent
	for _, ev := range events {
		if ev.Kind == domain.EventAssistantDelta {
			deltas = append(deltas, ev)
		}
	}
	return deltas
}

func joinedDeltaText(events []domain.ChatEvent) string {
	var out strings.Builder
	for _, ev := range deltaEvents(events) {
		out.WriteString(ev.Text)
	}
	return out.String()
}

func TestSecretSplitAcrossDeltasIsNeverEmittedRaw(t *testing.T) {
	h := newHarnessWithRedactor(t, maskProbe)
	info, _ := h.startAndInit()
	half := len(probeValue) / 2
	tail := " after " + strings.Repeat("w", 80) + " end"
	whole := "before " + probeValue + tail

	h.proc.emit(ProcessEvent{Kind: ProcTextDelta, Text: "before " + probeValue[:half]})
	h.proc.emit(ProcessEvent{Kind: ProcTextDelta, Text: probeValue[half:] + tail})
	h.proc.emit(ProcessEvent{Kind: ProcResult})
	waitFor(t, "flushed deltas", func() bool {
		return strings.Contains(joinedDeltaText(h.replayLen(info.ID)), "end")
	})

	events := h.replayLen(info.ID)
	for _, ev := range deltaEvents(events) {
		if strings.Contains(ev.Text, probeValue) {
			t.Fatalf("raw secret emitted in delta %q", ev.Text)
		}
	}
	if got, want := joinedDeltaText(events), maskProbe(whole); got != want {
		t.Fatalf("emitted text = %q, want %q", got, want)
	}
}

func TestDeltaReleasedAtWhitespaceBoundaryKeepingHoldBack(t *testing.T) {
	h := newHarness(t)
	info, _ := h.startAndInit()
	head := strings.Repeat("a", 30) + " "
	rest := strings.Repeat("b", 100)

	h.proc.emit(ProcessEvent{Kind: ProcTextDelta, Text: head + rest})
	h.proc.emit(ProcessEvent{Kind: ProcResult})
	waitFor(t, "flushed deltas", func() bool { return len(deltaEvents(h.replayLen(info.ID))) == 2 })

	deltas := deltaEvents(h.replayLen(info.ID))
	if deltas[0].Text != head {
		t.Fatalf("first release = %q, want %q", deltas[0].Text, head)
	}
	if deltas[1].Text != rest {
		t.Fatalf("flushed remainder = %q, want %q", deltas[1].Text, rest)
	}
}

func TestUnbrokenDeltaKeepsTailHeldOnceHoldCapIsExceeded(t *testing.T) {
	h := newHarness(t)
	info, _ := h.startAndInit()
	text := strings.Repeat("c", maxHoldRunes+10)

	h.proc.emit(ProcessEvent{Kind: ProcTextDelta, Text: text})
	h.proc.emit(ProcessEvent{Kind: ProcResult})
	waitFor(t, "forced and flushed deltas", func() bool { return len(deltaEvents(h.replayLen(info.ID))) == 2 })

	deltas := deltaEvents(h.replayLen(info.ID))
	if len(deltas[1].Text) != holdBackRunes || len(deltas[0].Text) != len(text)-holdBackRunes {
		t.Fatalf("forced release = %d, flushed tail = %d, want %d and %d", len(deltas[0].Text), len(deltas[1].Text), len(text)-holdBackRunes, holdBackRunes)
	}
}

func TestForcedReleaseNeverEmitsPartialSecretStraddlingTheCut(t *testing.T) {
	secret := "tok" + "_" + strings.Repeat("Z", 40)
	redact := func(text string) string { return strings.ReplaceAll(text, secret, "[REDACTED]") }
	head := strings.Repeat("a", maxHoldRunes-16)
	first := head + secret[:20]
	release, keep := splitHeld(first+strings.Repeat("b", 60), redact)
	if strings.Contains(redact(release), secret[:20]) {
		t.Fatalf("release %q leaks a partial secret prefix", release[len(release)-30:])
	}
	if release+keep != first+strings.Repeat("b", 60) {
		t.Fatal("release and keep do not reassemble the original text")
	}
}

func TestSecretStartingNearCapAndCompletedByNextDeltaIsNeverEmittedRaw(t *testing.T) {
	secret := "tok" + "_" + strings.Repeat("Z", 40)
	redact := func(text string) string { return strings.ReplaceAll(text, secret, "[REDACTED]") }
	head := strings.Repeat("a", maxHoldRunes-20)
	held := head + secret[:25]
	release, keep := splitHeld(held, redact)
	held = keep + secret[25:] + strings.Repeat("c", 100)
	second, rest := splitHeld(held, redact)
	emitted := redact(release) + redact(second) + redact(rest)
	if strings.Contains(emitted, secret[:20]) {
		t.Fatalf("secret emitted raw")
	}
	if !strings.Contains(emitted, "[REDACTED]") {
		t.Fatalf("secret was not redacted")
	}
}

func TestHeldDeltaIsFlushedBeforeNextNonDeltaEvent(t *testing.T) {
	h := newHarness(t)
	info, _ := h.startAndInit()

	h.proc.emit(ProcessEvent{Kind: ProcTextDelta, Text: "partial"})
	h.proc.emit(ProcessEvent{Kind: ProcAssistantText, Text: "full"})
	waitFor(t, "assistant text", func() bool {
		return countEvents(h.replayLen(info.ID), domain.EventAssistant, "full") == 1
	})

	events := h.replayLen(info.ID)
	if deltas := deltaEvents(events); len(deltas) != 1 || deltas[0].Text != "partial" {
		t.Fatalf("deltas = %+v, want single flushed partial", deltas)
	}
	if deltaIndex, assistantIndex := indexOfKind(events, domain.EventAssistantDelta), indexOfKind(events, domain.EventAssistant); deltaIndex > assistantIndex {
		t.Fatalf("flushed delta at %d after assistant text at %d", deltaIndex, assistantIndex)
	}
}

func TestStopFlushesHeldDeltaBeforeStoppedStatus(t *testing.T) {
	h := newHarness(t)
	info, _ := h.startAndInit()
	h.proc.emit(ProcessEvent{Kind: ProcTextDelta, Text: "unfinished words"})
	waitFor(t, "held delta processed", func() bool { return h.heldText(info.ID) == "unfinished words" })

	if err := (StopLead{Sessions: h.sessions}).Execute(testUser, info.ID); err != nil {
		t.Fatalf("StopLead: %v", err)
	}

	events := h.replayLen(info.ID)
	if got := joinedDeltaText(events); got != "unfinished words" {
		t.Fatalf("flushed text = %q", got)
	}
	if deltaIndex, stoppedIndex := indexOfKind(events, domain.EventAssistantDelta), indexOfStatus(events, string(domain.StateStopped)); deltaIndex < 0 || deltaIndex > stoppedIndex {
		t.Fatalf("delta at %d, stopped status at %d", deltaIndex, stoppedIndex)
	}
}

func indexOfKind(events []domain.ChatEvent, kind domain.EventKind) int {
	for i, ev := range events {
		if ev.Kind == kind {
			return i
		}
	}
	return -1
}

func indexOfStatus(events []domain.ChatEvent, text string) int {
	for i, ev := range events {
		if ev.Kind == domain.EventStatus && ev.Text == text {
			return i
		}
	}
	return -1
}

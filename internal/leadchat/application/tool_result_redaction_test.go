package application

import (
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

const (
	straddledValue = "sk-live-" + "SECRETVALUE"
	straddledMark  = "[REDACTED]"
)

func TestPumpToolResultRedactsSecretStraddlingTruncationCut(t *testing.T) {
	h := newHarnessWithRedactor(t, func(s string) string { return strings.ReplaceAll(s, straddledValue, straddledMark) })
	_, sub := h.startAndInit()
	secretStart := toolResultRunes - len(straddledValue)/2
	text := strings.Repeat("a", secretStart) + straddledValue + " tail"

	h.proc.emit(ProcessEvent{Kind: ProcToolResult, ToolUseID: "tu-cut", Text: text})

	ev := nextKind(t, sub.Live, domain.EventToolResult)
	if strings.Contains(ev.Text, "sk-") || strings.Contains(ev.Text, "SECRET") {
		t.Fatalf("truncated tool result leaked key fragment: %q", ev.Text)
	}
	if got := len([]rune(ev.Text)); got > toolResultRunes {
		t.Fatalf("tool result length = %d, want <= %d", got, toolResultRunes)
	}
}

func TestPumpRedactsProcErrorAndWarningText(t *testing.T) {
	for _, kind := range []ProcessEventKind{ProcError, ProcWarning} {
		h := newHarnessWithRedactor(t, func(s string) string { return strings.ReplaceAll(s, straddledValue, straddledMark) })
		_, sub := h.startAndInit()

		h.proc.emit(ProcessEvent{Kind: kind, Text: "failed " + straddledValue})

		want := domain.EventError
		if kind == ProcWarning {
			want = domain.EventStatus
		}
		ev := nextKind(t, sub.Live, want)
		if strings.Contains(ev.Text, "SECRET") || !strings.Contains(ev.Text, straddledMark) {
			t.Fatalf("%s text = %q, want redacted", kind, ev.Text)
		}
	}
}

package application

import (
	"regexp"
	"strings"
	"testing"
)

var (
	testPemOpen   = "-----BEGIN " + "PRIVATE KEY-----"
	testPemEndTag = "-----END " + "PRIVATE KEY"
	testPemClose  = testPemEndTag + "-----"
	testPemBody   = "\nMIIBVgIBADANBgkqhkiG9w0BAQEFAASC\n"
	testPemBlock  = testPemOpen + testPemBody + testPemClose
	testPemFull   = regexp.MustCompile(`(?s)` + regexp.QuoteMeta(testPemOpen) + `.*?` + regexp.QuoteMeta(testPemEndTag) + `[^\n]*?-----`)
	testPemOpenRe = regexp.MustCompile(`(?s)` + regexp.QuoteMeta(testPemOpen) + `.*$`)
)

func redactTestPem(text string) string {
	masked := testPemFull.ReplaceAllString(text, maskedText)
	return testPemOpenRe.ReplaceAllString(masked, maskedText)
}

func redactTestSecrets(text string) string {
	return redactTestPem(maskProbe(text))
}

func splitIntoChunks(text string, size int) []string {
	var chunks []string
	for start := 0; start < len(text); start += size {
		end := min(start+size, len(text))
		chunks = append(chunks, text[start:end])
	}
	return chunks
}

func TestPemBlockSplitAcrossDeltasIsHeldThenRedactedWhole(t *testing.T) {
	h := newHarnessWithRedactor(t, redactTestSecrets)
	info, _ := h.startAndInit()
	openPart := testPemOpen + testPemBody

	h.proc.emit(ProcessEvent{Kind: ProcTextDelta, Text: "Intro text "})
	for _, chunk := range splitIntoChunks(openPart, 5) {
		h.proc.emit(ProcessEvent{Kind: ProcTextDelta, Text: chunk})
	}
	waitFor(t, "pem block held", func() bool { return h.heldText(info.ID) == openPart })

	if got := joinedDeltaText(h.replayLen(info.ID)); got != "Intro text " {
		t.Fatalf("emitted while block open = %q, want only text before BEGIN", got)
	}

	h.proc.emit(ProcessEvent{Kind: ProcTextDelta, Text: testPemClose + " tail words"})
	h.proc.emit(ProcessEvent{Kind: ProcResult})
	want := redactTestSecrets("Intro text " + testPemBlock + " tail words")
	waitFor(t, "flushed pem deltas", func() bool { return joinedDeltaText(h.replayLen(info.ID)) == want })

	for _, ev := range deltaEvents(h.replayLen(info.ID)) {
		if strings.Contains(ev.Text, "MIIBVg") || strings.Contains(ev.Text, testPemOpen) {
			t.Fatalf("raw PEM content emitted in delta %q", ev.Text)
		}
	}
}

func TestPemBlockWithoutEndIsRedactedWhenFlushed(t *testing.T) {
	h := newHarnessWithRedactor(t, redactTestSecrets)
	info, _ := h.startAndInit()
	unfinished := "Plain " + testPemOpen + testPemBody

	h.proc.emit(ProcessEvent{Kind: ProcTextDelta, Text: unfinished})
	h.proc.emit(ProcessEvent{Kind: ProcResult})
	want := redactTestSecrets(unfinished)
	waitFor(t, "flushed unfinished pem", func() bool { return joinedDeltaText(h.replayLen(info.ID)) == want })

	if strings.Contains(joinedDeltaText(h.replayLen(info.ID)), "MIIBVg") {
		t.Fatalf("unfinished PEM body emitted raw")
	}
}

func TestForcedReleaseRedactsWholeRunBeforeEmitting(t *testing.T) {
	half := len(probeValue) / 2
	text := strings.Repeat("x", 4090) + probeValue + strings.Repeat("x", 910)
	tests := []struct {
		name   string
		chunks []string
	}{
		{name: "single delta", chunks: []string{text}},
		{name: "chunked deltas", chunks: splitIntoChunks(text, 1000)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarnessWithRedactor(t, redactTestSecrets)
			info, _ := h.startAndInit()
			for _, chunk := range tc.chunks {
				h.proc.emit(ProcessEvent{Kind: ProcTextDelta, Text: chunk})
			}
			h.proc.emit(ProcessEvent{Kind: ProcResult})
			want := maskProbe(text)
			waitFor(t, "forced deltas", func() bool { return joinedDeltaText(h.replayLen(info.ID)) == want })

			for _, ev := range deltaEvents(h.replayLen(info.ID)) {
				if strings.Contains(ev.Text, probeValue[:half]) {
					t.Fatalf("raw secret prefix emitted in delta %q", ev.Text)
				}
			}
		})
	}
}

func TestSplitHeldReportsOpenPemHeaderOnForcedFlush(t *testing.T) {
	held := testPemOpen + strings.Repeat("A", maxPemRunes)
	release, keep, failedAt, openPem := splitHeldFrom(held, identityRedact, noOpenCommand, 0)
	if release != held || keep != "" || failedAt != 0 || openPem != testPemOpen {
		t.Fatalf("got release %d runes, keep %d, failedAt %d, openPem %q", len(release), len(keep), failedAt, openPem)
	}
}

func TestUnclosedPemBlockContinuationAfterForcedFlushIsNeverEmittedRaw(t *testing.T) {
	h := newHarnessWithRedactor(t, redactTestSecrets)
	info, _ := h.startAndInit()
	body := strings.Repeat("B", maxPemRunes)
	continuation := strings.Repeat("C", 100) + "\n" + testPemClose

	h.proc.emit(ProcessEvent{Kind: ProcTextDelta, Text: testPemOpen + "\n" + body})
	waitFor(t, "forced pem flush", func() bool { return len(deltaEvents(h.replayLen(info.ID))) == 1 })

	h.proc.emit(ProcessEvent{Kind: ProcTextDelta, Text: continuation})
	h.proc.emit(ProcessEvent{Kind: ProcResult})
	waitFor(t, "continuation flushed", func() bool {
		return joinedDeltaText(h.replayLen(info.ID)) == maskedText+maskedText
	})

	for _, ev := range deltaEvents(h.replayLen(info.ID)) {
		if strings.Contains(ev.Text, "BBB") || strings.Contains(ev.Text, "CCC") || strings.Contains(ev.Text, testPemOpen) {
			t.Fatalf("raw pem content emitted in delta %q", ev.Text)
		}
	}
}

func TestSecretStraddlingForcedFlushBoundaryIsNeverEmittedRaw(t *testing.T) {
	h := newHarnessWithRedactor(t, redactTestSecrets)
	info, _ := h.startAndInit()
	first := strings.Repeat("a", maxPemRunes) + probeValue[:15]

	h.proc.emit(ProcessEvent{Kind: ProcTextDelta, Text: first})
	h.proc.emit(ProcessEvent{Kind: ProcTextDelta, Text: probeValue[15:] + " tail"})
	h.proc.emit(ProcessEvent{Kind: ProcResult})
	waitFor(t, "boundary deltas flushed", func() bool {
		return strings.Contains(joinedDeltaText(h.replayLen(info.ID)), "tail")
	})

	for _, ev := range deltaEvents(h.replayLen(info.ID)) {
		if strings.Contains(ev.Text, probeValue[:15]) {
			t.Fatalf("raw secret prefix emitted in delta %q", ev.Text[len(ev.Text)-40:])
		}
	}
	if !strings.Contains(joinedDeltaText(h.replayLen(info.ID)), maskedText) {
		t.Fatal("straddling secret was never redacted")
	}
}

func TestSplitHeldPemAndForcedCases(t *testing.T) {
	tests := []struct {
		name        string
		held        string
		wantRelease string
		wantKeep    string
	}{
		{name: "text before BEGIN released", held: "ab " + testPemOpen + testPemBody, wantRelease: "ab ", wantKeep: testPemOpen + testPemBody},
		{name: "open block fully held", held: testPemOpen + testPemBody, wantRelease: "", wantKeep: testPemOpen + testPemBody},
		{name: "closed block released whole", held: testPemBlock + " tail", wantRelease: testPemBlock, wantKeep: " tail"},
		{name: "closed block with prefix released whole", held: "pre " + testPemBlock, wantRelease: "pre " + testPemBlock, wantKeep: ""},
		{name: "END without closing fence stays held", held: testPemOpen + " x " + testPemEndTag, wantRelease: "", wantKeep: testPemOpen + " x " + testPemEndTag},
		{name: "open block over cap released whole", held: testPemOpen + strings.Repeat("A", maxPemRunes), wantRelease: testPemOpen + strings.Repeat("A", maxPemRunes), wantKeep: ""},
		{name: "unbroken run over cap keeps tail held", held: strings.Repeat("c", maxHoldRunes+1), wantRelease: strings.Repeat("c", maxHoldRunes+1-holdBackRunes), wantKeep: strings.Repeat("c", holdBackRunes)},
		{name: "unbroken run at cap stays held", held: strings.Repeat("c", maxHoldRunes), wantRelease: "", wantKeep: strings.Repeat("c", maxHoldRunes)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			release, keep := splitHeld(tc.held, identityRedact, noOpenCommand)

			if release != tc.wantRelease || keep != tc.wantKeep {
				t.Fatalf("splitHeld() released %d runes, kept %d runes; want release %d, keep %d", len(release), len(keep), len(tc.wantRelease), len(tc.wantKeep))
			}
		})
	}
}

package application

import (
	"regexp"
	"strings"
	"testing"
)

const multilineSecret = "hunter two"

var (
	blockFormValue    = regexp.MustCompile(`(?m)(password: [|>][-+]?)(\n[ \t]+[^\n]*)+`)
	jsonNextLineValue = regexp.MustCompile(`("password":\n[ \t]*)"[^"\n]*"`)
	escapedFormValue  = regexp.MustCompile(`(\\"token\\": \\")[^\\\n]*(\\")`)
)

func maskMultilineForms(text string) string {
	text = blockFormValue.ReplaceAllString(text, "password: "+maskedText)
	text = jsonNextLineValue.ReplaceAllString(text, `${1}"`+maskedText+`"`)
	return escapedFormValue.ReplaceAllString(text, "${1}"+maskedText+"${2}")
}

func emitInChunks(h *harness, text string, size int) {
	for _, chunk := range splitIntoChunks(text, size) {
		h.proc.emit(ProcessEvent{Kind: ProcTextDelta, Text: chunk})
	}
	h.proc.emit(ProcessEvent{Kind: ProcResult})
}

func TestMultilineSecretFormsSplitAcrossDeltasAreNeverEmittedRaw(t *testing.T) {
	tail := " " + strings.Repeat("w", 90) + " end"
	cases := []struct {
		name  string
		whole string
	}{
		{name: "yaml literal block", whole: "Config:\npassword: |\n  " + multilineSecret + "\n  more\nnext: ok" + tail},
		{name: "yaml folded block", whole: "Config:\npassword: >-\n  " + multilineSecret + "\nnext: ok" + tail},
		{name: "json value on next line", whole: "Body:\n\"password\":\n  \"" + multilineSecret + "\"" + tail},
		{name: "escaped json value with spaces", whole: `Body {\"token\": \"` + multilineSecret + `\"}` + tail},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarnessWithRedactor(t, maskMultilineForms)
			info, _ := h.startAndInit()

			emitInChunks(h, tt.whole, 7)

			want := maskMultilineForms(tt.whole)
			waitFor(t, "flushed multiline form", func() bool {
				return joinedDeltaText(h.replayLen(info.ID)) == want
			})
			for _, ev := range deltaEvents(h.replayLen(info.ID)) {
				if strings.Contains(ev.Text, multilineSecret) {
					t.Fatalf("raw secret emitted in delta %q", ev.Text)
				}
			}
		})
	}
}

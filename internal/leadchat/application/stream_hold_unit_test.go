package application

import (
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSplitHeldBoundaries(t *testing.T) {
	multibyteHead := strings.Repeat("é", 30) + " "
	multibyteRest := strings.Repeat("ü", 70)
	tests := []struct {
		name        string
		held        string
		wantRelease string
		wantKeep    string
	}{
		{name: "empty", held: "", wantRelease: "", wantKeep: ""},
		{name: "shorter than hold back", held: "short words", wantRelease: "", wantKeep: "short words"},
		{name: "exactly hold back length", held: strings.Repeat("x", holdBackRunes), wantRelease: "", wantKeep: strings.Repeat("x", holdBackRunes)},
		{name: "leading space one past hold back", held: " " + strings.Repeat("x", holdBackRunes), wantRelease: " ", wantKeep: strings.Repeat("x", holdBackRunes)},
		{name: "no boundary below cap", held: strings.Repeat("x", 200), wantRelease: "", wantKeep: strings.Repeat("x", 200)},
		{name: "multibyte boundary", held: multibyteHead + multibyteRest, wantRelease: multibyteHead, wantKeep: multibyteRest},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			release, keep := splitHeld(tc.held, plainLine(identityRedact))

			if release != tc.wantRelease || keep != tc.wantKeep {
				t.Fatalf("splitHeld() = (%q, %q), want (%q, %q)", release, keep, tc.wantRelease, tc.wantKeep)
			}
		})
	}
}

func identityRedact(text string) string { return text }

type plainLine func(string) string

func (p plainLine) Redact(text string) string {
	if p == nil {
		return text
	}
	return p(text)
}

func (p plainLine) Open(string) (int, bool) { return 0, false }

func (p plainLine) After(string) CommandLine { return p }

var runPattern = regexp.MustCompile("tok" + "en=A+")

func TestForcedReleaseRetriesOnlyAfterBufferGrowsAndBoundsRedactorCalls(t *testing.T) {
	calls := 0
	redact := func(text string) string {
		calls++
		return runPattern.ReplaceAllString(text, "[R]")
	}
	opener := "tok" + "en="
	delta := strings.Repeat("A", 100)
	held := opener
	failedAt := 0
	for range 100 {
		var release string
		release, held, failedAt, _ = splitHeldFrom(held+delta, plainLine(redact), failedAt)
		if release != "" {
			t.Fatalf("released %d bytes of an unbroken run with no consistent cut", len(release))
		}
	}
	const maxCalls = 100
	if calls > maxCalls {
		t.Fatalf("redactor called %d times over 100 deltas, want at most %d", calls, maxCalls)
	}
}

func TestForcedReleaseKeepsHoldBackTailInsteadOfReleasingWholeBuffer(t *testing.T) {
	held := strings.Repeat("A", maxPemRunes+1)
	release, keep, failedAt, openPem := splitHeldFrom(held, plainLine(identityRedact), 5000)
	if release != held[:len(held)-holdBackRunes] || keep != held[len(held)-holdBackRunes:] || failedAt != 0 || openPem != "" {
		t.Fatalf("forced release = %d bytes, keep %d, failedAt %d, openPem %q", len(release), len(keep), failedAt, openPem)
	}
}

func TestForcedReleaseBoundsHeldBufferPastHardCap(t *testing.T) {
	redact := func(text string) string { return runPattern.ReplaceAllString(text, "[R]") }
	held := "tok" + "en=" + strings.Repeat("A", maxPemRunes+1)

	release, keep, failedAt, _ := splitHeldFrom(held, plainLine(redact), 0)

	if release == "" || release+keep != held {
		t.Fatalf("release %d bytes, keep %d bytes of %d", len(release), len(keep), len(held))
	}
	if n := utf8.RuneCountInString(keep); n > holdBackRunes {
		t.Fatalf("kept %d runes past the hard cap, want at most %d", n, holdBackRunes)
	}
	if failedAt != 0 {
		t.Fatalf("failedAt = %d, want 0 after a forced cut", failedAt)
	}
}

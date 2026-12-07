package application

import (
	"regexp"
	"strings"
	"testing"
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
			release, keep := splitHeld(tc.held, identityRedact)

			if release != tc.wantRelease || keep != tc.wantKeep {
				t.Fatalf("splitHeld() = (%q, %q), want (%q, %q)", release, keep, tc.wantRelease, tc.wantKeep)
			}
		})
	}
}

func identityRedact(text string) string { return text }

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
		release, held, failedAt = splitHeldFrom(held+delta, redact, failedAt)
		if release != "" {
			t.Fatalf("released %d bytes of an unbroken run with no consistent cut", len(release))
		}
	}
	const maxCalls = 100
	if calls > maxCalls {
		t.Fatalf("redactor called %d times over 100 deltas, want at most %d", calls, maxCalls)
	}
}

func TestForcedReleaseAtHardCapReleasesWholeBuffer(t *testing.T) {
	held := strings.Repeat("A", maxPemRunes+1)
	release, keep, failedAt := splitHeldFrom(held, identityRedact, 5000)
	if release != held || keep != "" || failedAt != 0 {
		t.Fatalf("hard cap release = %d bytes, keep %d, failedAt %d", len(release), len(keep), failedAt)
	}
}

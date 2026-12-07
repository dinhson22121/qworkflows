package application

import (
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

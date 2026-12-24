package application

import (
	"regexp"
	"strings"
	"testing"
)

var colonValue = regexp.MustCompile(`(?m)(password:)[^\n]*`)

func maskColonValue(text string) string {
	return colonValue.ReplaceAllString(text, "$1 "+maskedText)
}

func TestWhitespaceCutInsideColonValueIsHeld(t *testing.T) {
	held := "password: correct horse battery " + strings.Repeat("z", 70)

	release, keep := splitHeld(held, maskColonValue, noOpenCommand)

	if release != "" || keep != held {
		t.Fatalf("released %q, want everything held", release)
	}
}

func TestCutFallsBackToLineBoundaryBeforeColonValue(t *testing.T) {
	intro := "intro line\n"
	held := intro + "password: correct horse battery " + strings.Repeat("z", 70)

	release, keep := splitHeld(held, maskColonValue, noOpenCommand)

	if release != intro {
		t.Fatalf("release = %q, want %q", release, intro)
	}
	emitted := maskColonValue(release) + maskColonValue(keep)
	if strings.Contains(emitted, "horse") || strings.Contains(emitted, "battery") {
		t.Fatalf("colon value leaked: %q", emitted)
	}
}

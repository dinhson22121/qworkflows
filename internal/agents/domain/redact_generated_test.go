package domain

import (
	"math/rand"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/agents/domain/commandgen"
)

const (
	generatorSeed  = 167
	generatedCount = 24000
	longValueCount = 2000
)

var generatorSecret = "Gen" + "Pass" + "58k"

func TestGeneratedCommandsHideOnlyTheSecret(t *testing.T) {
	assertGenerated(t, commandgen.Command)
}

func TestGeneratedArgumentListsHideOnlyTheSecret(t *testing.T) {
	assertGenerated(t, commandgen.List)
}

func assertGenerated(t *testing.T, generate func(*rand.Rand) string) {
	t.Helper()
	rng := rand.New(rand.NewSource(generatorSeed))
	failures := 0
	for range generatedCount {
		template := generate(rng)
		input, want := commandgen.Fill(template, generatorSecret)
		if got := Redact(input); got != want {
			failures++
			if failures <= 8 {
				t.Errorf("Redact(%q)\n got %q\nwant %q", input, got, want)
			}
		}
	}
	if failures > 0 {
		t.Fatalf("%d of %d generated commands wrong", failures, generatedCount)
	}
}

func TestGeneratedHarmlessCommandsStayUnchanged(t *testing.T) {
	assertGenerated(t, commandgen.Harmless)
}

func TestGeneratedRemoteCommandsHideOnlyTheSecret(t *testing.T) {
	assertGenerated(t, commandgen.Remote)
}

func TestGeneratedProseSpellingsHideOnlyTheSecret(t *testing.T) {
	assertGenerated(t, commandgen.Prose)
}

func TestGeneratedLongValueCommandsHideOnlyTheSecret(t *testing.T) {
	rng := rand.New(rand.NewSource(generatorSeed))
	for range longValueCount {
		input, want := commandgen.Fill(commandgen.Long(rng), generatorSecret)
		if got := Redact(input); got != want {
			t.Fatalf("len %d; got tail %q\nwant tail %q\nhead %.150q", len(input), got[max(len(got)-200, 0):], want[max(len(want)-200, 0):], input)
		}
	}
}

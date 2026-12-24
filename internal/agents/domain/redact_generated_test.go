package domain

import (
	"math/rand"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/agents/domain/commandgen"
)

const (
	generatorSeed  = 167
	generatedCount = 24000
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

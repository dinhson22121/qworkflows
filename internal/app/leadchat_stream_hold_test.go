package app

import (
	"context"
	"math/rand"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/dinhson22121/qworkflows/internal/agents/domain/commandgen"
	leadchatapp "github.com/dinhson22121/qworkflows/internal/leadchat/application"
	leadchatdomain "github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

const (
	holdPiece           = 3
	maxProseHoldRunes   = 80
	holdMeasureRepeats  = 8
	generatedStreams    = 1500
	longScriptSplits    = 200
	generatedStreamSeed = 167
)

func longestStreamHold(t *testing.T, text string) int {
	t.Helper()
	proc := &streamProcess{events: make(chan leadchatapp.ProcessEvent)}
	sessions := newStreamSessions(t, proc)
	info, err := leadchatapp.StartLead{Sessions: sessions}.Execute(context.Background(), streamUser, streamProject, "sonnet")
	if err != nil {
		t.Fatal(err)
	}
	sub, err := leadchatapp.SubscribeLead{Sessions: sessions}.Execute(streamUser, info.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(sub.Cancel)
	proc.events <- leadchatapp.ProcessEvent{Kind: leadchatapp.ProcInit, SessionID: "cli-1"}
	runes := []rune(text)
	emitted, longest := 0, 0
	for start := 0; start < len(runes); start += holdPiece {
		end := min(start+holdPiece, len(runes))
		proc.events <- leadchatapp.ProcessEvent{Kind: leadchatapp.ProcTextDelta, Text: string(runes[start:end])}
		proc.events <- leadchatapp.ProcessEvent{Kind: leadchatapp.ProcTextDelta}
		emitted += drainedRunes(sub.Live)
		longest = max(longest, end-emitted)
	}
	return longest
}

func drainedRunes(live <-chan leadchatdomain.ChatEvent) int {
	count := 0
	for {
		select {
		case ev := <-live:
			if ev.Kind == leadchatdomain.EventAssistantDelta {
				count += utf8.RuneCountInString(ev.Text)
			}
		default:
			return count
		}
	}
}

func TestProseMentioningToolsIsReleasedLikeOrdinaryProse(t *testing.T) {
	for name, sentence := range map[string]string{
		"ordinary": "The page now loads and the notes explain it well. ",
		"curl":     "We call curl here and then the notes explain it well. ",
		"login":    "The docker login page and the mysql notes explain it well. ",
		"tools":    "Both sshpass and redis-cli are tools that people often use. ",
	} {
		got := longestStreamHold(t, strings.Repeat(sentence, holdMeasureRepeats))
		t.Logf("%s: longest hold %d runes", name, got)
		if got > maxProseHoldRunes {
			t.Errorf("%s: longest hold %d runes, want at most %d", name, got, maxProseHoldRunes)
		}
	}
}

func TestLeadStreamSecretAfterEarlierMentionIsNeverEmittedRaw(t *testing.T) {
	first := "We used curl earlier (" + strings.Repeat("a", 320) + ") && curl -sS -X POST -H 'Content-Type: application/json' --connect-timeout 10 -u admin:"
	text := first + streamCommandSecret + " https://example.com\n"
	assertCommandStream(t, text, []string{first, text[len(first):]})
}

func TestGeneratedStreamsMatchCompleteRedaction(t *testing.T) {
	rng := rand.New(rand.NewSource(generatedStreamSeed))
	generators := []func(*rand.Rand) string{commandgen.Command, commandgen.List}
	for range generatedStreams {
		template := generators[rng.Intn(len(generators))](rng)
		if rng.Intn(2) == 0 {
			template = strings.Repeat("prose word ", rng.Intn(14)) + template
		}
		text := strings.ReplaceAll(template, commandgen.SecretSlot, streamCommandSecret)
		assertCommandStream(t, text, randomPieces(rng, text))
		if t.Failed() {
			return
		}
	}
}

func randomPieces(rng *rand.Rand, text string) []string {
	var pieces []string
	longest := 1 + rng.Intn(40)
	for len(text) > 0 {
		size := min(1+rng.Intn(longest), len(text))
		pieces, text = append(pieces, text[:size]), text[size:]
	}
	return pieces
}

func TestLeadStreamSecretInsideLongEncodedScriptIsNeverEmittedRaw(t *testing.T) {
	rng := rand.New(rand.NewSource(generatedStreamSeed))
	text := `{"command":"` + strings.Repeat(`echo step one\n`, 20) + `docker login -p \\\n  ` + streamCommandSecret + ` ghcr.io"}`
	for range longScriptSplits {
		assertCommandStream(t, text, randomPieces(rng, text))
	}
}

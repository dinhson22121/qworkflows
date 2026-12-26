package app

import (
	"context"
	"math/rand"
	"strings"
	"testing"
	"unicode/utf8"

	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
	"github.com/dinhson22121/qworkflows/internal/agents/domain/commandgen"
	leadchatapp "github.com/dinhson22121/qworkflows/internal/leadchat/application"
	leadchatdomain "github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

const (
	holdPiece           = 3
	maxProseHoldRunes   = 80
	holdMeasureRepeats  = 8
	generatedStreams    = 1500
	longScriptSplits    = 40
	longValueStreams    = 100
	longValuePiece      = 120
	generatedStreamSeed = 167
	raceSampleDivisor   = 4
)

func underRace(samples int) int {
	if raceEnabled {
		return samples / raceSampleDivisor
	}
	return samples
}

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
	generators := []func(*rand.Rand) string{commandgen.Command, commandgen.List, commandgen.Harmless, commandgen.Remote, commandgen.Prose}
	for range generatedStreams {
		template := generators[rng.Intn(len(generators))](rng)
		if rng.Intn(2) == 0 {
			template = prefixProse(rng, template)
		}
		text, _ := commandgen.Fill(template, streamCommandSecret)
		assertCommandStream(t, text, randomPieces(rng, text))
		if t.Failed() {
			return
		}
	}
}

func TestGeneratedLongValueStreamsNeverEmitTheSecret(t *testing.T) {
	rng := rand.New(rand.NewSource(generatedStreamSeed))
	for range underRace(longValueStreams) {
		text, _ := commandgen.Fill(commandgen.Long(rng), streamCommandSecret)
		assertCommandStream(t, text, chunks(text, holdPiece+rng.Intn(longValuePiece)))
		if t.Failed() {
			return
		}
	}
}

func TestLeadStreamCommandWithPemArgumentIsNeverEmittedRaw(t *testing.T) {
	first := "curl -d \"-----BEGIN CERTIFICATE-----\n" + strings.Repeat("A", 540) + "\n-----END CERTIFICATE-----\" -u admin:"
	text := first + streamCommandSecret + " https://example.com\n"
	assertCommandStream(t, text, []string{first, text[len(first):]})
}

func prefixProse(rng *rand.Rand, template string) string {
	prose := strings.Repeat("prose word ", rng.Intn(14))
	if strings.HasPrefix(template, "\t") {
		prose += "\n"
	}
	return prose + template
}

const maxStreamedPieces = 200

func chunks(text string, size int) []string {
	var pieces []string
	for len(text) > size {
		pieces, text = append(pieces, text[:size]), text[size:]
	}
	return append(pieces, text)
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
	text := `{"command":"` + strings.Repeat(`echo step one\n`, 400) + `docker login\t-p\t` + streamCommandSecret + ` ghcr.io"}`
	for range underRace(longScriptSplits) {
		assertCommandStream(t, text, chunks(text, len(text)/maxStreamedPieces+1+rng.Intn(longValuePiece)))
	}
}

func TestLeadStreamProseRecipeAndLabelSecretsAreNeverEmittedRaw(t *testing.T) {
	long := streamCommandSecret + strings.Repeat("k9", 60)
	for _, text := range []string{
		"you can curl localhost -u admin:" + streamCommandSecret + " and more words follow here\n",
		"please run mysql mydb -p" + long + " then read the rest of this line\n",
		"Command:curl -u admin:" + streamCommandSecret + " https://x\n",
		"all:\n\t@-curl -u admin:" + streamCommandSecret + " x\n",
	} {
		for k := 1; k < len(text); k++ {
			pieces := []string{text[:k], text[k:]}
			want := agentsdomain.Redact(text)
			events := streamPieces(t, pieces)
			if got := joinedDeltas(events); got != want || strings.Contains(got, "StreamCmd") {
				t.Fatalf("pieces %q: streamed %q, want %q", pieces, got, want)
			}
		}
	}
}

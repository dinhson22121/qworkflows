package app

import (
	"math/rand"
	"strings"
	"testing"

	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
)

const (
	streamCommandSecret = "Stream" + "Cmd" + "Pass" + "77x"
	streamRandomSeed    = 166
	streamRandomSplits  = 40
)

func streamCommandForms() []string {
	forms := rawStreamCommandForms()
	for i := range forms {
		forms[i] = strings.Repeat("prose word ", 12) + forms[i]
	}
	return forms
}

func rawStreamCommandForms() []string {
	s := streamCommandSecret
	return []string{
		"docker login -u dev -p '" + s + "' ghcr.io\n",
		"curl -sS -X POST -H 'Content-Type: application/json' --connect-timeout 10 -u admin:" + s + " https://api.example.com\n",
		`curl -u "admin:` + s + `" https://api.example.com` + "\n",
		"curl --user=admin:" + s + " https://api.example.com\n",
		"redis-cli -a '" + s + "' ping\n",
		"sshpass -p '" + s + "' ssh host\n",
		"sshpass -p" + s + " ssh host\n",
		"mysql -u root -p'" + s + "' mydb\n",
		"curl \\\n  -u admin:" + s + " \\\n  https://api.example.com\n",
		"curl \\\n  -sS -X POST \\\n  -H 'Content-Type: application/json' \\\n  --connect-timeout 10 \\\n  -u admin:" + s + " \\\n  https://api.example.com\n",
		`{"command":"curl -u \"admin:` + s + `\" x"}` + "\n",
		"curl -su admin:" + s + " https://api.example.com\n",
		"curl -sSuadmin:" + s + " https://api.example.com\n",
		"helm registry login -u dev -p " + s + " ghcr.io\n",
		"az login -p " + s + "\n",
		"redis-cli --pass " + s + " ping\n",
	}
}

func TestLeadStreamCommandSecretAtEverySplitPosition(t *testing.T) {
	for _, text := range streamCommandForms() {
		for k := 1; k < len(text); k++ {
			assertCommandStream(t, text, []string{text[:k], text[k:]})
		}
	}
}

func TestLeadStreamCommandSecretAtRandomThreeWaySplits(t *testing.T) {
	rng := rand.New(rand.NewSource(streamRandomSeed))
	for _, text := range streamCommandForms() {
		for range streamRandomSplits {
			i := 1 + rng.Intn(len(text)-2)
			j := i + 1 + rng.Intn(len(text)-i-1)
			assertCommandStream(t, text, []string{text[:i], text[i:j], text[j:]})
		}
	}
}

func assertCommandStream(t *testing.T, text string, pieces []string) {
	t.Helper()
	want := agentsdomain.Redact(text)
	events := streamPieces(t, pieces)
	if got := joinedDeltas(events); got != want {
		t.Fatalf("pieces %q: streamed %q, want %q", pieces, got, want)
	}
	assertNoSecretInEvents(t, events, []string{streamCommandSecret})
}

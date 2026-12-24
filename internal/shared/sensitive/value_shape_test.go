package sensitive

import (
	"math/rand"
	"strings"
	"testing"
)

var realIdentifiers = []string{
	"workspaceLayoutTest2", "my-long-branch-name-12", "TestPermissionDuplicateRequestID", "qw_language_theme_v2",
	"processedRecordsCount2024", "user_id", "created_at", "HTTPServerConfig", "parseJSONBody", "max_retry_count",
	"feature-login-flow-v3", "TestRedactHidesNewForms", "agent_session_store", "ticketKeyFromBranch",
	"sort_by_created", "get_user_by_email", "readOnlyTools", "AutoAllowParams", "ws-terminal-layout", "buildHistoryGroup",
}

var generatedAlphabets = map[string]string{
	"hex":    "0123456789abcdef",
	"base62": "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz",
	"base64": "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz+/",
}

func generatedToken(rng *rand.Rand, alphabet string, length int) string {
	var b strings.Builder
	for range length {
		b.WriteByte(alphabet[rng.Intn(len(alphabet))])
	}
	return b.String()
}

func TestRealIdentifiersStayVisible(t *testing.T) {
	for _, id := range realIdentifiers {
		t.Run(id, func(t *testing.T) {
			if LooksLikeSecret(id) {
				t.Fatalf("LooksLikeSecret(%q) = true, want false", id)
			}
		})
	}
}

func TestGeneratedTokensAreSecretInEveryAlphabet(t *testing.T) {
	const samples = 10000
	cases := []struct {
		alphabet string
		length   int
	}{{"base62", 20}, {"base64", 24}, {"base64", 40}, {"base64", 64}, {"hex", 32}}
	for _, c := range cases {
		rng := rand.New(rand.NewSource(164))
		hidden := 0
		for range samples {
			if !LooksLikeSecret(generatedToken(rng, generatedAlphabets[c.alphabet], c.length)) {
				hidden++
			}
		}
		if hidden > 0 {
			t.Fatalf("%s/%d: %d of %d generated tokens are visible", c.alphabet, c.length, hidden, samples)
		}
	}
}

func TestUUIDAndWordHexIDsStayVisible(t *testing.T) {
	for _, id := range []string{"90300815-ce78-40cf-aa38-392e4200faf7", "agent-a2dd12e5a322df872"} {
		if LooksLikeSecret(id) {
			t.Fatalf("LooksLikeSecret(%q) = true, want false", id)
		}
	}
}

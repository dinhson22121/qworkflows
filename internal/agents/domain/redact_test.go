package domain

import (
	"strings"
	"testing"
)

type redactCase struct {
	name  string
	input string
	want  string
}

var (
	fakeOpenAIKey   = "sk-" + strings.Repeat("ab12", 4)
	fakeGitHubToken = "ghp_" + strings.Repeat("A1", 10)
	fakeFinePAT     = "github_pat_" + strings.Repeat("Z9_", 7)
	fakeSlackToken  = "xoxb-" + "1234567890-abcdef"
	fakeAWSKey      = "AKIA" + "IOSFODNN7EXAMPLE"
	fakeGoogleKey   = "AIza" + strings.Repeat("Q", 35)
	fakeJWT         = "eyJhbGciOiJIUzI1NiJ9" + "." + "eyJzdWIiOiIxIn0" + "." + "c2lnbmF0dXJl"
	fakePEMBlock    = "-----BEGIN " + "RSA PRIVATE KEY-----\nMIIEpAIBAAKCAQEA0synthetic\n-----END " + "RSA PRIVATE KEY-----"
)

var secretCases = []redactCase{
	{
		name:  "pem private key block is replaced across lines",
		input: "key:\n" + fakePEMBlock + "\nend",
		want:  "key:\n" + RedactedMarker + "\nend",
	},
	{
		name:  "openai style key is replaced",
		input: "use " + fakeOpenAIKey + " now",
		want:  "use " + RedactedMarker + " now",
	},
	{
		name:  "github classic token is replaced",
		input: "gh token " + fakeGitHubToken,
		want:  "gh token " + RedactedMarker,
	},
	{
		name:  "github fine grained pat is replaced",
		input: fakeFinePAT,
		want:  RedactedMarker,
	},
	{
		name:  "slack token is replaced",
		input: "slack " + fakeSlackToken,
		want:  "slack " + RedactedMarker,
	},
	{
		name:  "aws access key id is replaced",
		input: "id=" + fakeAWSKey,
		want:  "id=" + RedactedMarker,
	},
	{
		name:  "google api key is replaced",
		input: fakeGoogleKey,
		want:  RedactedMarker,
	},
	{
		name:  "jwt is replaced",
		input: "jwt " + fakeJWT,
		want:  "jwt " + RedactedMarker,
	},
	{
		name:  "bearer keeps the word and redacts the token",
		input: "Bearer abcdefgh12345",
		want:  "Bearer " + RedactedMarker,
	},
	{
		name:  "key equals value is redacted",
		input: "password=hunter2",
		want:  "password=" + RedactedMarker,
	},
	{
		name:  "key colon value is redacted and keeps separator spacing",
		input: "client_secret: s3cr3tvalue",
		want:  "client_secret: " + RedactedMarker,
	},
	{
		name:  "json key value is redacted",
		input: `{"refresh_token": "abc123xyz"}`,
		want:  `{"refresh_token": "` + RedactedMarker + `"}`,
	},
	{
		name:  "url query value is redacted and stops at ampersand",
		input: "https://example.test/cb?access_token=abc123&state=1",
		want:  "https://example.test/cb?access_token=" + RedactedMarker + "&state=1",
	},
	{
		name:  "quoted assignment value is redacted inside quotes",
		input: `token="abc"`,
		want:  `token="` + RedactedMarker + `"`,
	},
	{
		name:  "key match is case insensitive",
		input: "PASSWORD: hunter2",
		want:  "PASSWORD: " + RedactedMarker,
	},
	{
		name:  "hyphenated api-key header is redacted",
		input: "X-Api-Key: abc123",
		want:  "X-Api-Key: " + RedactedMarker,
	},
	{
		name:  "authorization assignment with bearer value leaves no token behind",
		input: "authorization: Bearer abcdefgh12345",
		want:  "authorization: " + RedactedMarker + " " + RedactedMarker,
	},
	{
		name:  "multiple secrets in one line are all redacted",
		input: "token=aaa123 password: bbb456",
		want:  "token=" + RedactedMarker + " password: " + RedactedMarker,
	},
}

var untouchedCases = []redactCase{
	{name: "plain prose is untouched", input: "hello world, nothing to see here."},
	{name: "token count sentence is untouched", input: "token count is 5"},
	{name: "plural tokens key is untouched", input: "tokens: 5"},
	{name: "plural passwords key is untouched", input: "passwords: none"},
	{name: "password word without separator is untouched", input: "the password reset page"},
	{name: "key with empty value is untouched", input: "token: "},
	{name: "short sk prefix is untouched", input: "sk-short"},
	{name: "sk inside a word is untouched", input: "task-ABCDEFGHIJKLMNOPQRSTUV"},
	{name: "short bearer value is untouched", input: "Bearer abc"},
	{name: "lowercase bearer prose is untouched", input: "the bearer certificate expired"},
	{name: "bare jwt header prefix is untouched", input: "eyJ"},
}

func TestRedactReplacesSecrets(t *testing.T) {
	for _, tt := range secretCases {
		t.Run(tt.name, func(t *testing.T) {
			if got := Redact(tt.input); got != tt.want {
				t.Fatalf("Redact(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestRedactKeepsOrdinaryText(t *testing.T) {
	for _, tt := range untouchedCases {
		t.Run(tt.name, func(t *testing.T) {
			if got := Redact(tt.input); got != tt.input {
				t.Fatalf("Redact(%q) = %q, want unchanged", tt.input, got)
			}
		})
	}
}

func TestRedactIsIdempotent(t *testing.T) {
	inputs := make([]string, 0, len(secretCases)+len(untouchedCases))
	for _, tt := range secretCases {
		inputs = append(inputs, tt.input)
	}
	for _, tt := range untouchedCases {
		inputs = append(inputs, tt.input)
	}
	for _, input := range inputs {
		t.Run(input, func(t *testing.T) {
			once := Redact(input)
			if twice := Redact(once); twice != once {
				t.Fatalf("Redact is not idempotent: once=%q twice=%q", once, twice)
			}
		})
	}
}

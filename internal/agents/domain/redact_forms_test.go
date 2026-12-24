package domain

import (
	"strings"
	"testing"
	"time"
)

var (
	fakeStripeLive    = "sk_" + "live_" + strings.Repeat("a", 24)
	fakeStripeRestr   = "rk_" + "live_" + strings.Repeat("b", 24)
	fakeStripeTest    = "sk_" + "test_" + strings.Repeat("c", 24)
	fakeWebhookSecret = "whsec_" + strings.Repeat("d", 24)
	fakeGitLabPAT     = "glpat-" + strings.Repeat("e", 20)
	fakeNPMToken      = "npm_" + strings.Repeat("f", 36)
	fakePyPIToken     = "pypi-" + strings.Repeat("g", 40)
	fakeHFToken       = "hf_" + strings.Repeat("h", 34)
	fakeAWSSession    = "ASIA" + strings.Repeat("J", 16)
	fakePGPBlock      = "-----BEGIN " + "PGP PRIVATE KEY BLOCK-----\nlQOYBGdemo\n-----END " + "PGP PRIVATE KEY BLOCK-----"
)

var formSecretCases = []redactCase{
	{name: "single quoted key with single quoted value", input: `'password': 'x y'`, want: `'password': '` + RedactedMarker + `'`},
	{name: "single quoted key with double quoted value", input: `'api_key': "xyz"`, want: `'api_key': "` + RedactedMarker + `"`},
	{name: "single quoted key with raw value", input: `'token': abc`, want: `'token': ` + RedactedMarker},
	{name: "backtick value after equals is redacted", input: "password = `abc def`", want: "password = `" + RedactedMarker + "`"},
	{name: "backtick value after colon is redacted", input: "token: `abc def`", want: "token: `" + RedactedMarker + "`"},
	{name: "acronym db pass key is redacted", input: "DBPass=hunter", want: "DBPass=" + RedactedMarker},
	{name: "acronym ssh key is redacted", input: "SSHKey: abc", want: "SSHKey: " + RedactedMarker},
	{name: "acronym tls key is redacted", input: "TLSKey=abc", want: "TLSKey=" + RedactedMarker},
	{name: "acronym aws auth is redacted", input: "AWSAuth=abc", want: "AWSAuth=" + RedactedMarker},
	{name: "acronym jwt key is redacted", input: "JWTKey: abc", want: "JWTKey: " + RedactedMarker},
	{name: "url password keeps scheme user and host", input: "https://user:SECRET@host.io/x", want: "https://user:" + RedactedMarker + "@host.io/x"},
	{name: "url password without user keeps host", input: "https://:SECRET@host.io/x", want: "https://:" + RedactedMarker + "@host.io/x"},
	{name: "url password with port keeps port", input: "postgres://app:p4ss@db:5432/app", want: "postgres://app:" + RedactedMarker + "@db:5432/app"},
	{name: "yaml literal block value is redacted with its body", input: "password: |\n  line one\n  line two\nnext: 1", want: "password: " + RedactedMarker + "\nnext: 1"},
	{name: "yaml folded block value is redacted with its body", input: "password: >-\n  folded secret\nnext: 1", want: "password: " + RedactedMarker + "\nnext: 1"},
	{name: "yaml block body with blank line is redacted", input: "token: |\n  a\n\n  b\nnext: 1", want: "token: " + RedactedMarker + "\nnext: 1"},
	{name: "yaml block under nested key stops at sibling", input: "creds:\n  password: |\n    s1\n    s2\n  user: bob", want: "creds:\n  password: " + RedactedMarker + "\n  user: bob"},
	{name: "yaml block without body is redacted", input: "password: |\n", want: "password: " + RedactedMarker + "\n"},
	{name: "json value on next line is redacted", input: "\"password\":\n  \"abc def\"", want: "\"password\":\n  \"" + RedactedMarker + "\""},
	{name: "json raw value on next line is redacted", input: "\"token\":\n  123", want: "\"token\":\n  " + RedactedMarker},
	{name: "escaped json value with spaces is redacted", input: `{\"token\": \"p1 p2\"}`, want: `{\"token\": \"` + RedactedMarker + `\"}`},
	{name: "escaped json value without spaces is redacted", input: `{\"token\":\"abc\"}`, want: `{\"token\":\"` + RedactedMarker + `\"}`},
	{name: "unterminated escaped json value runs to end of text", input: `{\"token\": \"abc`, want: `{\"token\": \"` + RedactedMarker},
	{name: "unterminated escaped json value stops at line break", input: "{\\\"token\\\": \\\"abc\nnext", want: "{\\\"token\\\": \\\"" + RedactedMarker + "\nnext"},
	{name: "stripe live secret key is redacted", input: fakeStripeLive, want: RedactedMarker},
	{name: "stripe live restricted key is redacted", input: fakeStripeRestr, want: RedactedMarker},
	{name: "stripe test secret key is redacted", input: fakeStripeTest, want: RedactedMarker},
	{name: "webhook signing secret is redacted", input: fakeWebhookSecret, want: RedactedMarker},
	{name: "gitlab pat is redacted", input: fakeGitLabPAT, want: RedactedMarker},
	{name: "npm token is redacted", input: fakeNPMToken, want: RedactedMarker},
	{name: "pypi token is redacted", input: fakePyPIToken, want: RedactedMarker},
	{name: "hugging face token is redacted", input: fakeHFToken, want: RedactedMarker},
	{name: "aws session key id is redacted", input: fakeAWSSession, want: RedactedMarker},
	{name: "azure account key value is redacted up to whitespace", input: "AccountKey=abc==;x=1 next", want: "AccountKey=" + RedactedMarker + " next"},
	{name: "pgp private key block is redacted across lines", input: "key\n" + fakePGPBlock + "\nend", want: "key\n" + RedactedMarker + "\nend"},
}

var formOrdinaryCases = []redactCase{
	{name: "keyboard key with true value is untouched", input: "keyboard: true"},
	{name: "monkey assignment is untouched", input: "monkey = 1"},
	{name: "go short declaration is untouched", input: "key := range m"},
	{name: "python for loop is untouched", input: "for key, value in d"},
	{name: "author with name is untouched", input: "author: Jane"},
	{name: "passage word is untouched", input: "passage"},
	{name: "url with port and path is untouched", input: "http://host:8080/path@v1"},
	{name: "clock time is untouched", input: "12:30:45"},
	{name: "git remote is untouched", input: "git@github.com:org/repo"},
	{name: "ssh url remote is untouched", input: "ssh://git@github.com:org/repo"},
	{name: "primary key phrase is untouched", input: "primary key"},
	{name: "sql primary key is untouched", input: "PRIMARY KEY (id)"},
	{name: "markdown table row is untouched", input: "| name | value |"},
	{name: "ticket prefix description is untouched", input: "QES-143 new content"},
	{name: "ticket prefix with colon is untouched", input: "QES-143: new content"},
	{name: "https url without credentials is untouched", input: "https://example.test/docs"},
	{name: "note with block scalar indicator is untouched", input: "note: |\n  password here"},
	{name: "json title on next line is untouched", input: "\"title\":\n  \"abc def\""},
	{name: "escaped json without sensitive key is untouched", input: `{\"title\": \"hello world\"}`},
	{name: "npm config name is untouched", input: "npm_config_registry"},
	{name: "hf model name is untouched", input: "hf_model_name"},
	{name: "short stripe prefix is untouched", input: "sk_live_short"},
	{name: "short gitlab prefix is untouched", input: "glpat-short"},
	{name: "task live word is untouched", input: "task_live_abcdefghijklmnopqrstuvwxyz"},
	{name: "pgp word in prose is untouched", input: "the PGP private key was rotated"},
}

var formOverRedactedCases = []redactCase{
	{name: "tokens count is redacted as today", input: "tokens: 1200", want: "tokens: " + RedactedMarker},
	{name: "max tokens setting is redacted as today", input: "max_tokens=4096", want: "max_tokens=" + RedactedMarker},
	{name: "quoted tokens input is redacted as today", input: `"tokens_input": 574`, want: `"tokens_input": ` + RedactedMarker},
}

func TestRedactReplacesFormsAddedByQES154(t *testing.T) {
	for _, tt := range formSecretCases {
		t.Run(tt.name, func(t *testing.T) {
			if got := Redact(tt.input); got != tt.want {
				t.Fatalf("Redact(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestRedactKeepsOrdinaryFormsUnchanged(t *testing.T) {
	for _, tt := range formOrdinaryCases {
		t.Run(tt.name, func(t *testing.T) {
			if got := Redact(tt.input); got != tt.input {
				t.Fatalf("Redact(%q) = %q, want unchanged", tt.input, got)
			}
		})
	}
}

func TestRedactKeepsTodaysOverRedactionUnchanged(t *testing.T) {
	for _, tt := range formOverRedactedCases {
		t.Run(tt.name, func(t *testing.T) {
			if got := Redact(tt.input); got != tt.want {
				t.Fatalf("Redact(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestRedactFormsAreIdempotent(t *testing.T) {
	for _, tt := range formSecretCases {
		t.Run(tt.name, func(t *testing.T) {
			once := Redact(tt.input)
			if twice := Redact(once); twice != once {
				t.Fatalf("Redact is not idempotent: once=%q twice=%q", once, twice)
			}
		})
	}
}

func TestRedactHostileInputsStayFast(t *testing.T) {
	const bound = 10 * time.Second
	const size = 50_000
	units := map[string]string{
		"repeated colon key": "a:",
		"repeated quotes":    `'password': '`,
		"repeated backslash": `{\"token\": \"`,
		"repeated scheme":    "https://u:",
		"repeated block":     "password: |\n  x\n",
		"repeated json key":  `"password":` + "\n",
	}
	for name, unit := range units {
		input := strings.Repeat(unit, size/len(unit))
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			Redact(input)
			if elapsed := time.Since(start); elapsed > bound {
				t.Fatalf("Redact took %v on %d bytes, bound %v", elapsed, len(input), bound)
			}
		})
	}
}

package domain

import (
	"strings"
	"testing"
)

const ordinaryConversation = "User: please refactor the parser so the keyboard handler is simpler.\n" +
	"Assistant: I read internal/parser/parse.go and tokens: 1200 were counted in the trace at 12:30:45.\n" +
	"```go\nfor key, value := range m {\n\tprocess(key, value)\n}\n```\n" +
	"The build log says author: Jane and the URL is http://localhost:8080/api/v1 while git@github.com:org/repo is the remote.\n" +
	"| name | status |\n|---|---|\n| parser | done |\n" +
	"Run `make check` then open the PRIMARY KEY (id) section of the schema; max_tokens=4096 is the default.\n"

var benchInputs = map[string]string{
	"ordinary":     strings.Repeat(ordinaryConversation, 200_000/len(ordinaryConversation)+1)[:200_000],
	"colon_run":    strings.Repeat("a:", 100_000),
	"quote_run":    strings.Repeat(`'password': '`, 15_000),
	"backslash":    strings.Repeat(`{\"token\": \"`, 15_000),
	"scheme_run":   strings.Repeat("https://u:", 20_000),
	"block_run":    strings.Repeat("password: |\n  x\n", 15_000),
	"json_key_run": strings.Repeat(`"password":`+"\n", 20_000),
}

func BenchmarkRedact(b *testing.B) {
	for name, input := range benchInputs {
		b.Run(name, func(b *testing.B) {
			b.SetBytes(int64(len(input)))
			for range b.N {
				Redact(input)
			}
		})
	}
}

func BenchmarkRedactDescriptions(b *testing.B) {
	descriptions := make([]string, 300)
	for i := range descriptions {
		descriptions[i] = "QES-143 implement the workspace feed filter for agent " + strings.Repeat("word ", 20+i%10) + "and check token usage"
	}
	b.ResetTimer()
	for range b.N {
		for _, description := range descriptions {
			Redact(description)
		}
	}
}

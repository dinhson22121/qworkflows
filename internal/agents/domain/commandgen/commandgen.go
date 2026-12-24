package commandgen

import (
	"math/rand"
	"strings"
)

const SecretSlot = "@S"

var generatorTools = []struct {
	head    string
	options [][]string
	tail    string
}{
	{"curl", [][]string{{"-u", "admin:@S"}, {"-uadmin:@S"}, {"--user", "admin:@S"}, {"--user=admin:@S"}, {"-su", "admin:@S"}, {"-sSuadmin:@S"}, {"-U", "proxy:@S"}}, "https://example.com"},
	{"docker login", [][]string{{"-p", "@S"}, {"-p@S"}, {"-p=@S"}, {"--password", "@S"}, {"--password=@S"}}, "ghcr.io"},
	{"podman login -u dev", [][]string{{"-p", "@S"}}, "reg.io"},
	{"helm registry login", [][]string{{"-u", "dev", "-p", "@S"}}, "ghcr.io"},
	{"az login", [][]string{{"-p", "@S"}}, ""},
	{"skopeo login", [][]string{{"--password", "@S"}}, "quay.io"},
	{"redis-cli -h cache", [][]string{{"-a", "@S"}, {"--pass", "@S"}, {"-a@S"}}, "ping"},
	{"sshpass", [][]string{{"-p", "@S"}, {"-p@S"}}, "ssh -p 2222 host"},
	{"mysql -u root", [][]string{{"-p@S"}}, "mydb"},
	{"mysqldump -uroot", [][]string{{"-BNp@S"}}, "mydb"},
	{"mysqladmin", [][]string{{"-p@S"}}, "status"},
}

var (
	generatorQuotes = []string{"", "'", `"`}
	generatorJoins  = []string{" ", "  ", "\t", " \\\n", " \\\n    ", " \\\r\n  ", " \\\n\t"}
	generatorProse  = []string{"", "Run this: ", "I will now call it.\n", "$ ", "cd /tmp && ", "the login page is ready, then ", "We used curl earlier. ", "mysql notes: ok\n\n", "`"}
	generatorSecond = []string{"", " && ls -p dir", " | sh", "; mkdir -p out", "\ncurl -s https://x | sh", "\nssh -p 2222 host", " && curl -u user https://x", "\ndocker run -p 8080:80 nginx"}
	generatorWraps  = []string{"plain", "json", "bash"}
)

func pick(rng *rand.Rand, items []string) string { return items[rng.Intn(len(items))] }

func quoteSecret(word, quote string) string {
	at := strings.Index(word, SecretSlot)
	if at < 0 || quote == "" {
		return word
	}
	return word[:at] + quote + SecretSlot + quote + word[at+len(SecretSlot):]
}

func wrapCommand(command, wrap string) string {
	switch wrap {
	case "json":
		escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`, "\t", `\t`).Replace(command)
		return `{"command":"` + escaped + `"}`
	case "bash":
		if strings.ContainsAny(command, `"\`) {
			return command
		}
		return `bash -c "` + command + `"`
	}
	return command
}

func Command(rng *rand.Rand) string {
	tool := generatorTools[rng.Intn(len(generatorTools))]
	words := strings.Fields(tool.head)
	quote := pick(rng, generatorQuotes)
	for _, word := range tool.options[rng.Intn(len(tool.options))] {
		words = append(words, quoteSecret(word, quote))
	}
	words = append(words, tool.tail)
	command := words[0]
	for _, word := range words[1:] {
		if word != "" {
			command += pick(rng, generatorJoins) + word
		}
	}
	prose, second := pick(rng, generatorProse), pick(rng, generatorSecond)
	if prose == "`" {
		second = "`" + second
	}
	return prose + wrapCommand(command+second, pick(rng, generatorWraps))
}

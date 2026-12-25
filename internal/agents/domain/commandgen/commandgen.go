package commandgen

import (
	"math/rand"
	"strings"
)

const (
	SecretSlot = "@S"
	DashedSlot = "@D"
)

func Fill(template, secret string) (input, want string) {
	input = strings.NewReplacer(SecretSlot, secret, DashedSlot, "-"+secret).Replace(template)
	want = strings.NewReplacer(SecretSlot, "[REDACTED]", DashedSlot, "[REDACTED]").Replace(template)
	return input, want
}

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
	{"mariadb -u root", [][]string{{"-p@S"}}, "mydb"},
	{"mariadb-dump", [][]string{{"-p@S"}}, "mydb"},
	{"mongosh -u admin", [][]string{{"-p", "@S"}, {"--password", "@S"}, {"--password=@S"}}, "mydb"},
	{"mongo -u admin", [][]string{{"-p@S"}}, "mydb"},
	{"mongodump", [][]string{{"-p", "@S"}}, "--out dump"},
	{"nerdctl login", [][]string{{"-p", "@S"}}, "ghcr.io"},
	{"buildah login", [][]string{{"-p", "@S"}}, "quay.io"},
	{"crane auth login", [][]string{{"-p", "@S"}}, "ghcr.io"},
	{"oras login", [][]string{{"--password", "@S"}}, "ghcr.io"},
	{"skopeo copy", [][]string{{"--creds", "dev:@S"}, {"--src-creds=dev:@S"}, {"--dest-creds", "dev:@S"}}, "docker://reg.io/a"},
	{"ldapsearch -x -D cn=admin", [][]string{{"-w", "@S"}, {"-w@S"}}, "-b dc=x"},
	{"smbclient //host/share", [][]string{{"-U", "admin%@S"}, {"-Uadmin%@S"}, {"--user=admin%@S"}}, ""},
	{"sqlcmd -S db -U sa", [][]string{{"-P", "@S"}, {"-P@S"}}, "-Q x"},
	{"plink -P 22", [][]string{{"-pw", "@S"}}, "dev@host"},
	{"pscp", [][]string{{"-pw", "@S"}}, "a dev@host:b"},
	{"zip -r", [][]string{{"-P", "@S"}}, "a.zip dir"},
	{"unzip", [][]string{{"-P", "@S"}}, "a.zip"},
	{"openssl pkcs12 -in a.p12", [][]string{{"-passin", "pass:@S"}, {"-passout", "pass:@S"}}, "-nodes"},
}

var (
	generatorQuotes = []string{"", "'", `"`}
	generatorJoins  = []string{" ", "  ", "\t", " \\\n", " \\\n    ", " \\\r\n  ", " \\\n\t"}
	generatorProse  = []string{"", "Run this: ", "I will now call it.\n", "$ ", "cd /tmp && ", "the login page is ready, then ", "We used curl earlier. ", "mysql notes: ok\n\n", "`"}
	generatorSecond = []string{"", " && ls -p dir", " | sh", "; mkdir -p out", "\ncurl -s https://x | sh", "\nssh -p 2222 host", " && curl -u user https://x", "\ndocker run -p 8080:80 nginx", " && curl -u second:@S x", "\r\nmysql -p@S db", "\n\t@/usr/bin/redis-cli -a @S ping"}
	generatorWraps  = []string{"plain", "json", "bash"}
	wrappers        = []string{"", "", "", "sudo ", "sudo -u root ", "env A=1 ", "PGHOST=db ", "time ", "exec ", "timeout 10 ", "nohup ", "xargs -0 "}
	substitutions   = [][]string{nil, nil, {"-d", "$(cat p.json)"}, {"-h", "$(cat $(ls a))"}, {"-d", `"$(echo "a b")"`}, {"-h", "`cat h`"}, {"-d", `$(echo \')`}, {"-d", `$(echo \))`}, {"-d", `$(echo \")`}, {"-d", `$(echo \()`}, {"-d", `$(printf 'a\')`}, {"-d", `"$(echo \"a)\")"`}, {"-h", "`echo \\``"}, {"-d", `'a\'`}, {"-d", `'x)\'`}}
	listOpens       = []string{"", "CMD ", "subprocess.run(", "command: ", "exec.Command("}
	listJoins       = []string{", ", ",", ",\n  ", " ,\n\t"}
	listEnds        = []string{"", "\n", "\ncurl -s https://x | sh", "\nRUN cp -P a b"}
)

func pick(rng *rand.Rand, items []string) string { return items[rng.Intn(len(items))] }

func quoteSecret(word, quote string) string {
	at := strings.Index(word, SecretSlot)
	if at < 0 || quote == "" {
		return word
	}
	return word[:at] + quote + SecretSlot + quote + word[at+len(SecretSlot):]
}

func wrapCommand(rng *rand.Rand, command, wrap string) string {
	switch wrap {
	case "json":
		escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`, "\t", `\t`).Replace(command)
		return `{"command":"` + longPrefix(rng) + escaped + `"}`
	case "bash":
		if strings.ContainsAny(command, `"\`) {
			return command
		}
		return `bash -c "` + command + `"`
	}
	return command
}

func longPrefix(rng *rand.Rand) string {
	if rng.Intn(8) != 0 {
		return ""
	}
	return strings.Repeat(`echo step one\n`, rng.Intn(250))
}

func List(rng *rand.Rand) string {
	tool := generatorTools[rng.Intn(len(generatorTools))]
	words := strings.Fields(tool.head)
	words = append(words, dashed(rng, tool.options[rng.Intn(len(tool.options))])...)
	words = append(words, strings.Fields(tool.tail)...)
	open := pick(rng, listOpens)
	quotes := []string{`"`, "'"}
	closing := "]"
	switch open {
	case "subprocess.run(":
		open, closing = open+"[", "])"
	case "exec.Command(":
		quotes, closing = []string{`"`, "`"}, ")"
	default:
		open += "["
	}
	return pick(rng, generatorProse[:len(generatorProse)-1]) + wrapCommand(rng, open+joinList(rng, words, pick(rng, quotes))+closing+pick(rng, listEnds), pick(rng, []string{"plain", "json"}))
}

func dashed(rng *rand.Rand, options []string) []string {
	out := append([]string(nil), options...)
	last := len(out) - 1
	if last > 0 && out[last] == SecretSlot && rng.Intn(3) == 0 {
		out[last] = DashedSlot
	}
	return out
}

func joinList(rng *rand.Rand, words []string, quote string) string {
	list := quote + words[0] + quote
	for _, word := range words[1:] {
		list += pick(rng, listJoins) + quote + word + quote
	}
	return list
}

func Command(rng *rand.Rand) string {
	tool := generatorTools[rng.Intn(len(generatorTools))]
	words := strings.Fields(tool.head)
	prose, second := pick(rng, generatorProse), pick(rng, generatorSecond)
	substitution := substitutions[rng.Intn(len(substitutions))]
	if prose == "`" {
		second, substitution = "`"+second, nil
	}
	words = append(words, substitution...)
	quote := pick(rng, generatorQuotes)
	for _, word := range tool.options[rng.Intn(len(tool.options))] {
		words = append(words, quoteSecret(word, quote))
	}
	words = append(words, tool.tail)
	command := pick(rng, wrappers) + words[0]
	for _, word := range words[1:] {
		if word != "" {
			command += pick(rng, generatorJoins) + word
		}
	}
	return prose + wrapCommand(rng, command+second, pick(rng, generatorWraps))
}

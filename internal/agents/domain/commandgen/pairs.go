package commandgen

import (
	"encoding/pem"
	"math/rand"
	"strings"
)

var (
	remoteWrappers = []string{
		"", "ssh host ", "ssh user@host ", "ssh -p 22 host ", "sudo ssh -i key user@host ",
		"docker exec db ", "docker exec -it db ", "docker run img ", "docker run --rm -it img ", "docker compose exec db ", "docker compose run --rm app ", "docker-compose exec db ",
		"podman exec db ", "podman run -it img ", "sudo docker exec db ", "docker --context prod exec db ",
		"kubectl exec pod ", "kubectl exec -it pod ", "kubectl exec pod -- ", "kubectl exec -n prod -it pod -- ", "kubectl -n prod exec pod ",
		"docker exec -u root db ", "docker run --name x -v a:b img ", "kubectl exec deploy/app -c main -- ", "ssh host sudo ",
		"docker exec db sudo ", "docker exec db env A=1 ", "sshpass -e ssh host ", "ssh host docker exec db ", "LANG=C ssh host ",
	}
	shellWrappers  = []string{"bash -c ", "sh -c ", "ssh host ", "docker exec db sh -c ", "kubectl exec pod -- sh -c ", "su - app -c "}
	shellTargets   = []string{"docker exec $(docker ps -q) ", "docker exec \"$CID\" ", "kubectl exec $(cat pod) -- "}
	binaryDirs     = []string{"", "", "/usr/bin/", "/usr/local/bin/", "./bin/"}
	recipePrefixes = []string{"", "", "\t", "\t@", "\t-", "\t@-", "\t+", "all:\n\t@", "cmd=", "Command:"}
	longValueProse = []string{"", "Run this: ", "I will now call it.\n", "$ ", "cd /tmp && ", "`"}
	proseLeads     = []string{"you can ", "please run ", "then ", "We should ", "To test, "}
	proseSpellings = []struct {
		tool, word string
		options    [][]string
	}{
		{"curl", "localhost", [][]string{
			{"-u", "admin:@S"}, {"-uadmin:@S"}, {"-su", "admin:@S"}, {"-sSuadmin:@S"}, {"-u=admin:@S"}, {"--user", "admin:@S"}, {"--user=admin:@S"},
			{"-U", "proxy:@S"}, {"-Uproxy:@S"}, {"-sU", "proxy:@S"}, {"--proxy-user", "proxy:@S"}, {"--proxy-user=proxy:@S"},
		}},
		{"mysql", "mydb", [][]string{{"-p@S"}, {"-BNp@S"}, {"-vp@S"}, {"-p=@S"}}},
		{"mariadb", "mydb", [][]string{{"-p@S"}, {"-sp@S"}}},
		{"mysqldump", "mydb", [][]string{{"-p@S"}, {"-BNp@S"}}},
	}
)

func Remote(rng *rand.Rand) string {
	tool := generatorTools[rng.Intn(len(generatorTools))]
	words := strings.Fields(tool.head)
	words[0] = pick(rng, binaryDirs) + words[0]
	options := tool.options[rng.Intn(len(tool.options))]
	wrapper := pick(rng, remoteWrappers)
	recipe := pick(rng, recipePrefixes)
	if rng.Intn(3) == 0 && recipe == "" {
		words = append(append(strings.Fields(wrapper), words...), options...)
		return "[" + joinList(rng, append(words, strings.Fields(tool.tail)...), `"`) + "]"
	}
	if rng.Intn(8) == 0 {
		wrapper = pick(rng, shellTargets)
	}
	quote := pick(rng, generatorQuotes)
	for _, word := range options {
		words = append(words, quoteSecret(word, quote))
	}
	words = append(words, strings.Fields(tool.tail)...)
	command := recipe + wrapper + strings.Join(words, " ")
	if rng.Intn(6) == 0 {
		command = shellQuoted(rng, strings.Join(words, " "))
	}
	return wrapCommand(rng, command+pick(rng, generatorSecond), pick(rng, []string{"plain", "plain", "json"}))
}

func shellQuoted(rng *rand.Rand, command string) string {
	quote := `"`
	if strings.Contains(command, quote) || (!strings.Contains(command, "'") && rng.Intn(2) == 0) {
		quote = "'"
	}
	if strings.Contains(command, quote) {
		return command
	}
	return pick(rng, shellWrappers) + quote + command + quote
}

func Prose(rng *rand.Rand) string {
	spelling := proseSpellings[rng.Intn(len(proseSpellings))]
	quote := pick(rng, generatorQuotes)
	words := []string{pick(rng, proseLeads) + spelling.tool, spelling.word}
	for _, word := range spelling.options[rng.Intn(len(spelling.options))] {
		words = append(words, quoteSecret(word, quote))
	}
	return wrapCommand(rng, strings.Join(words, " ")+pick(rng, []string{"", " and then stop", "\nnext line", " | sh"}), pick(rng, []string{"plain", "plain", "json"}))
}

func longValue(rng *rand.Rand) string {
	size := 100 + rng.Intn(3500)
	switch rng.Intn(3) {
	case 0:
		block := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: make([]byte, size*3/4)})
		return `"` + string(block) + `"`
	case 1:
		return `'{"note": "` + strings.Repeat("abc def ", size/8) + `"}'`
	}
	return `"$(printf '%s' ` + strings.Repeat("A", size) + `)"`
}

func Long(rng *rand.Rand) string {
	heads := []string{"curl -d %v -u admin:@S https://x", "curl -H %v --proxy-user p:@S x", "docker login -u %v -p @S ghcr.io", "redis-cli -h %v -a @S ping", "mysql -h %v -u root -p@S db"}
	value := longValue(rng)
	command := strings.Replace(pick(rng, heads), "%v", value, 1)
	if rng.Intn(4) == 0 {
		words := strings.Fields(strings.Replace(pick(rng, heads), "%v", "VALUE", 1))
		list := "[" + joinList(rng, words, `"`) + "]"
		return strings.Replace(list, "VALUE", strings.Repeat("A", 100+rng.Intn(3500)), 1)
	}
	return pick(rng, longValueProse) + wrapCommand(rng, command+pick(rng, []string{"", "\n", " | sh"}), pick(rng, []string{"plain", "plain", "json"}))
}

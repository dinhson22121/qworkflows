package domain

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

const toolBash = "Bash"

var (
	heredocStart = regexp.MustCompile(`<<-?\s*['"]?(\w+)['"]?`)
	assignment   = regexp.MustCompile(`^\w+=`)
	redirection  = regexp.MustCompile(`\d*>&\d|&>>?`)
)

type commandRule struct {
	kind  ActivityKind
	words []string
}

// The first rule that matches any part of a command line wins.
var commandRules = []commandRule{
	{ActivityTesting, []string{"go test", "cargo test", "cargo nextest", "npm test", "npm run test", "pnpm test", "yarn test", "pytest", "jest", "vitest", "npx playwright", "npx vitest", "npx jest", "node --test", "make test", "make jstest", "make check", "mvn test", "mvn verify", "gradle test", "./gradlew test", "./mvnw test"}},
	{ActivityBuilding, []string{"go build", "go vet", "cargo build", "cargo check", "cargo clippy", "docker build", "docker compose build", "npm run build", "pnpm build", "yarn build", "tsc", "npx tsc", "make build", "make", "mvn package", "mvn install", "gradle build", "./gradlew build"}},
	{ActivityVersioning, []string{"git commit", "git push", "git merge", "git rebase", "git pull", "git switch", "git checkout", "git worktree", "gh pr", "gh run"}},
	{ActivityWeb, []string{"curl", "wget"}},
}

var readingCommands = []string{
	"cat", "head", "tail", "less", "ls", "find", "grep", "rg", "wc", "awk", "jq", "sed -n", "sort", "uniq", "cut", "tree", "stat", "file", "diff",
	"git status", "git log", "git diff", "git show", "git branch", "git grep", "git blame",
}

var neutralCommands = []string{"cd", "echo", "printf", "pwd", "true", "sleep", "export", "set", "date"}

func classifyCommand(line string) ActivityKind {
	parts := splitCommands(redirection.ReplaceAllString(dropHeredocs(line), " "))
	for _, rule := range commandRules {
		if slices.ContainsFunc(parts, func(words []string) bool { return matchesAny(words, rule.words) }) {
			return rule.kind
		}
	}
	meaningful := slices.DeleteFunc(parts, func(words []string) bool { return matchesAny(words, neutralCommands) })
	if len(meaningful) == 0 {
		return ActivityRunning
	}
	for _, words := range meaningful {
		if !matchesAny(words, readingCommands) {
			return ActivityRunning
		}
	}
	return ActivityReading
}

func matchesAny(words, prefixes []string) bool {
	return slices.ContainsFunc(prefixes, func(prefix string) bool {
		wanted := strings.Fields(prefix)
		return len(words) >= len(wanted) && slices.Equal(words[:len(wanted)], wanted)
	})
}

func dropHeredocs(line string) string {
	var kept []string
	terminator := ""
	for _, row := range strings.Split(line, "\n") {
		if terminator != "" {
			if strings.TrimSpace(row) == terminator {
				terminator = ""
			}
			continue
		}
		kept = append(kept, row)
		if found := heredocStart.FindStringSubmatch(row); found != nil {
			terminator = found[1]
		}
	}
	return strings.Join(kept, "\n")
}

func splitCommands(line string) [][]string {
	var parts [][]string
	var words []string
	var word strings.Builder
	var quote rune
	endWord := func() {
		if word.Len() > 0 {
			words = append(words, word.String())
			word.Reset()
		}
	}
	endCommand := func() {
		endWord()
		if trimmed := commandWords(words); len(trimmed) > 0 {
			parts = append(parts, trimmed)
		}
		words = nil
	}
	for _, char := range line {
		switch {
		case quote != 0:
			if char == quote {
				quote = 0
				continue
			}
			word.WriteRune(char)
		case char == '\'' || char == '"':
			quote = char
		case strings.ContainsRune(";|&\n()", char):
			endCommand()
		case char == ' ' || char == '\t':
			endWord()
		default:
			word.WriteRune(char)
		}
	}
	endCommand()
	return parts
}

func commandWords(words []string) []string {
	start := slices.IndexFunc(words, func(word string) bool {
		return !assignment.MatchString(word) && word != "sudo" && word != "time" && word != "env"
	})
	if start < 0 {
		return nil
	}
	kept := slices.Clone(words[start:])
	if strings.HasPrefix(kept[0], "/") {
		kept[0] = path.Base(kept[0])
	}
	return kept
}

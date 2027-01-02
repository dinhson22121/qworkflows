package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	questionWindowLines = 30
	questionLeadLines   = 3
	minChoices          = 2
	idBytes             = 6
)

const (
	cursorGroup = 1
	numberGroup = 2
)

var (
	choiceLine  = regexp.MustCompile(`^\s*(?:│\s*)?(?:([❯›>●])\s*)?(\d{1,2})\.\s+\S`)
	inputPrompt = regexp.MustCompile(`^\s*(?:│\s*)?[❯›>](?:\s|$)`)
	ruleLine    = regexp.MustCompile(`─{10,}`)
	yesNoSuffix = regexp.MustCompile(`(?i)(\(y/n\)|\[y/n\])\s*$`)
)

type choice struct {
	line   int
	number int
	cursor bool
}

type OpenQuestion struct {
	ID   string
	Keys []Key
}

func (q OpenQuestion) Accepts(key Key) bool {
	return slices.Contains(q.Keys, key)
}

func Question(screen string) string {
	return ReadQuestion(screen).ID
}

func ReadQuestion(screen string) OpenQuestion {
	lines := trimmedLines(screen)
	if len(lines) == 0 {
		return OpenQuestion{}
	}
	if yesNoSuffix.MatchString(lines[len(lines)-1]) {
		return OpenQuestion{ID: digest(lines[len(lines)-1:]), Keys: []Key{KeyYes, KeyNo, KeyEnter}}
	}
	return choiceQuestion(lines)
}

func trimmedLines(screen string) []string {
	lines := strings.Split(strings.ReplaceAll(screen, "\r\n", "\n"), "\n")
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	if from := len(lines) - questionWindowLines; from > 0 {
		lines = lines[from:]
	}
	return lines
}

func choiceQuestion(lines []string) OpenQuestion {
	choices := parseChoices(lines)
	cursor := lastCursor(choices)
	if cursor < 0 {
		return OpenQuestion{}
	}
	run := choiceRun(choices, cursor)
	if len(run) < minChoices {
		return OpenQuestion{}
	}
	first, last := run[0].line, run[len(run)-1].line
	if isRule(lines, first-1) || hasInputBox(lines[last+1:]) {
		return OpenQuestion{}
	}
	return OpenQuestion{ID: digest(lines[max(first-questionLeadLines, 0) : last+1]), Keys: choiceKeys(run)}
}

func choiceKeys(run []choice) []Key {
	keys := []Key{KeyUp, KeyDown, KeyEnter}
	for _, c := range run {
		if key := Key(strconv.Itoa(c.number)); isChoiceKey(key) {
			keys = append(keys, key)
		}
	}
	return keys
}

func isRule(lines []string, at int) bool {
	return at >= 0 && ruleLine.MatchString(lines[at])
}

func hasInputBox(lines []string) bool {
	for i, line := range lines {
		if isRule(lines, i-1) && inputPrompt.MatchString(line) {
			return true
		}
	}
	return false
}

func parseChoices(lines []string) []choice {
	var out []choice
	for i, line := range lines {
		m := choiceLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		number, err := strconv.Atoi(m[numberGroup])
		if err != nil {
			continue
		}
		out = append(out, choice{line: i, number: number, cursor: m[cursorGroup] != ""})
	}
	return out
}

func lastCursor(choices []choice) int {
	for i := len(choices) - 1; i >= 0; i-- {
		if choices[i].cursor {
			return i
		}
	}
	return -1
}

func choiceRun(choices []choice, at int) []choice {
	first := at
	for first > 0 && choices[first-1].number == choices[first].number-1 {
		first--
	}
	last := at
	for last+1 < len(choices) && choices[last+1].number == choices[last].number+1 {
		last++
	}
	return choices[first : last+1]
}

func digest(lines []string) string {
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:idBytes])
}

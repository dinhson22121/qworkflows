package domain

import (
	"slices"
	"strings"
)

const (
	maxSegmentWords = 24
	maxQuotedWord   = 256
	maxLabelBytes   = 32
)

var (
	commandWrappers  = []string{"sudo", "doas", "env", "time", "nohup", "nice", "xargs", "exec", "command", "timeout", "watch", "stdbuf", "setsid", "then", "do", "else", "elif", "if", "while", "until", "!", "-exec", "-execdir", "RUN", "CMD", "ENTRYPOINT"}
	switchOptions    = []string{"-i", "-t", "-it", "-ti", "-d", "--rm", "--interactive", "--tty", "--detach"}
	ordinaryCommands = []string{"find", "go", "npm", "npx", "yarn", "pnpm", "git", "tar", "ls", "cat", "grep", "rg", "cd", "cp", "mv", "rm", "mkdir", "rsync", "scp", "kubectl", "apt", "apt-get", "brew", "pip", "pip3", "make", "chmod", "chown", "du", "vim", "head", "tail", "which", "man", "touch", "less", "wc", "sed", "awk"}
)

type commandSegment struct {
	words []string
	glued bool
}

type commandStanding int

const (
	notACommand commandStanding = iota
	asCommand
	inProse
)

func standingOf(text string, hit commandHit) commandStanding {
	start := pathStart(text, hit.start)
	bare := start == hit.start
	if isRecipeLine(text, hit.start) || isRecipeLine(text, afterRecipeMarks(text, start)) {
		return asCommand
	}
	if followsLabel(text, start) && followedByArgument(text, hit) {
		return asCommand
	}
	if start > 0 && isQuoteByte(text[start-1]) {
		if !wrappedInQuote(text[hit.end:], text[start-1]) {
			return asCommand
		}
		start--
		if start > 0 && text[start-1] == escapeChar {
			start--
		}
	}
	segment := segmentBefore(text, start)
	switch {
	case segment.glued:
		return notACommand
	case len(segment.words) == 0 || segment.words[0] == "--" || wrapped(segment.words) || startsRemoteCommand(segment.words):
		return asCommand
	case !bare || takesValue(segment.words[0]) || runsOrdinary(segment.words):
		return notACommand
	case followedByArgument(text, hit):
		return asCommand
	case hit.tool.proseValue != nil:
		return inProse
	}
	return notACommand
}

func isRecipeLine(text string, at int) bool {
	start := recipeStart(text, at)
	if start == at {
		return false
	}
	for start > 0 && (text[start-1] == ' ' || text[start-1] == '\t') {
		start--
	}
	return start == 0 || text[start-1] == '\n' || encodedBlankBefore(text, start)
}

func afterRecipeMarks(text string, at int) int {
	for at < len(text) && containsByte("@+-", text[at]) {
		at++
	}
	return at
}

func recipeStart(text string, at int) int {
	for at > 0 && containsByte("@+-", text[at-1]) {
		at--
	}
	return at
}

func followsLabel(text string, at int) bool {
	if at == 0 || (text[at-1] != ':' && text[at-1] != '=') {
		return false
	}
	start := at - 1
	for start > 0 && at-start <= maxLabelBytes && (isASCIILetter(text[start-1]) || text[start-1] == '_') {
		start--
	}
	return start < at-1 && (start == 0 || containsByte(" \t\r\n\"'`([{,;", text[start-1]) || (text[start-1] == escapeChar && containsByte("nrt", text[start])))
}

func pathStart(text string, at int) int {
	start := at
	for start > 0 && (isNameByte(text[start-1]) || containsByte("/.~${}", text[start-1])) {
		start--
	}
	if start > 0 && start < at && text[start-1] == escapeChar && containsByte("nrt", text[start]) {
		start++
	}
	return start
}

func wrappedInQuote(rest string, quote byte) bool {
	return rest != "" && (rest[0] == quote || (rest[0] == escapeChar && len(rest) > 1 && rest[1] == quote))
}

func isOption(word string) bool {
	return len(word) > 1 && word[0] == '-'
}

func segmentBefore(text string, at int) commandSegment {
	var segment commandSegment
	for len(segment.words) < maxSegmentWords {
		end, lineStart := skipBack(text, at)
		if lineStart || endsSegment(text, end, end < at) || (len(segment.words) == 0 && end < at && opensFieldValue(text, end)) {
			return segment
		}
		if end == at && len(segment.words) == 0 {
			last := text[end-1]
			segment.glued = last != '*' && !isQuoteByte(last)
			return segment
		}
		from := substitutionStart(text, end, wordStart(text, end))
		if from == end {
			return segment
		}
		segment.words = append(segment.words, strings.Trim(text[from:end], "\"'`\\"))
		at = from
	}
	return segment
}

func opensFieldValue(text string, end int) bool {
	return isQuoteByte(text[end-1]) && strings.HasSuffix(strings.TrimRight(text[max(end-maxQuotedWord, 0):end-1], " "), ":")
}

func substitutionStart(text string, end, from int) int {
	if text[end-1] != ')' {
		return from
	}
	base := max(end-maxQuotedWord, 0)
	if open := strings.LastIndex(text[base:end], "$("); open >= 0 {
		return base + open
	}
	return from
}

func takesValue(word string) bool {
	return isOption(word) && !slices.Contains(switchOptions, word)
}

func wordStart(text string, end int) int {
	from := end
	if quote := text[end-1]; isQuoteByte(quote) {
		from = max(strings.LastIndexByte(text[max(end-maxQuotedWord, 0):end-1], quote)+max(end-maxQuotedWord, 0), 0)
	}
	for from > 0 && end-from < maxQuotedWord && !containsByte(" \t\r\n,;|&([\"'`", text[from-1]) && !encodedBlankBefore(text, from) {
		from--
	}
	return from
}

func endsSegment(text string, end int, spaced bool) bool {
	switch c := text[end-1]; {
	case containsByte(";|&([{`", c):
		return true
	case containsByte("$#>%:", c):
		return spaced
	default:
		return !spaced && isQuoteByte(c)
	}
}

func encodedBlankBefore(text string, at int) bool {
	return at >= 2 && text[at-2] == escapeChar && containsByte("nrt", text[at-1])
}

func skipBack(text string, at int) (int, bool) {
	for at > 0 {
		switch c := text[at-1]; {
		case c == ' ' || c == '\t' || c == '\r' || c == ',':
			at--
		case c == '\n':
			before := strings.TrimSuffix(text[:at-1], "\r")
			switch {
			case strings.HasSuffix(before, `\`):
				at = len(before) - 1
			case strings.HasSuffix(strings.TrimRight(before, " \t"), ","):
				at--
			default:
				return at, true
			}
		case encodedBlankBefore(text, at):
			slashes := at - 1 - len(strings.TrimRight(text[:at-1], `\`))
			if c == 'n' && slashes < 3 {
				return at, true
			}
			at -= 1 + slashes
		default:
			return at, false
		}
	}
	return 0, true
}

func wrapped(words []string) bool {
	for i, word := range words {
		switch {
		case slices.Contains(commandWrappers, commandName(word)):
			return true
		case isAssignment(word) || isOption(word) || isDuration(word):
		case isOrdinary(word) || i+1 >= len(words) || !isOption(words[i+1]):
			return false
		}
	}
	return onlyAssignments(words)
}

func isDuration(word string) bool {
	return word != "" && strings.Trim(word, "0123456789.smhd") == "" && word[0] >= '0' && word[0] <= '9'
}

func onlyAssignments(words []string) bool {
	return !slices.ContainsFunc(words, func(word string) bool { return !isAssignment(word) })
}

func isAssignment(word string) bool {
	name, _, found := strings.Cut(word, "=")
	return found && name != "" && !strings.ContainsFunc(name, func(r rune) bool { return r > 127 || !isNameByte(byte(r)) })
}

func runsOrdinary(words []string) bool {
	for i := len(words) - 1; i >= 0; i-- {
		name := commandName(words[i])
		switch {
		case slices.Contains(commandWrappers, name) || isAssignment(name):
		case name == "ssh":
			return slices.ContainsFunc(words[:i], isOrdinary)
		default:
			return runsOrdinaryFrom(name, words[:i])
		}
	}
	return false
}

func runsOrdinaryFrom(name string, nearer []string) bool {
	verb := slices.IndexFunc(nearer, func(word string) bool { return slices.Contains(containerVerbs, word) })
	if verb >= 0 && slices.Contains(containerTools, name) {
		return slices.ContainsFunc(nearer[:verb], isOrdinary)
	}
	return isOrdinary(name)
}

func commandName(word string) string {
	bare := strings.TrimLeft(word, "@+-")
	if label := strings.LastIndexAny(bare, ":="); label >= 0 {
		bare = bare[label+1:]
	}
	if bare == "ssh" || slices.Contains(commandWrappers, bare) || slices.Contains(containerTools, bare) {
		return bare
	}
	return word
}

func isOrdinary(word string) bool {
	return slices.Contains(ordinaryCommands, word)
}

func followedByArgument(text string, hit commandHit) bool {
	at := hit.end
	for at < len(text) && containsByte(" \t\r\n,\\\"'`", text[at]) {
		if text[at] == escapeChar && at+1 < len(text) && containsByte("nrt", text[at+1]) {
			at++
		}
		at++
	}
	end := at
	for end < len(text) && end-at < maxQuotedWord && !containsByte(" \t\r\n\\", text[end]) {
		end++
	}
	if end == len(text) {
		return true
	}
	word := text[at:end]
	return strings.HasPrefix(word, "-") || slices.Contains(hit.tool.verbs, word) || isArgumentLike(word)
}

func isArgumentLike(word string) bool {
	bare := strings.TrimRight(word, ".,:;!?)")
	return strings.ContainsAny(bare, "/.:$=@\"'")
}

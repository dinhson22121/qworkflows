package domain

import (
	"bytes"
	"slices"
	"strings"
	"unicode"
)

type textSpan struct{ start, end int }

type commandArgs struct {
	tool       *commandTool
	text       string
	pending    bool
	secretNext bool
	loggedIn   bool
	prose      bool
	option     string
	spans      []textSpan
}

func (a *commandArgs) take(word commandWord) bool {
	dashed := len(word.value) > 0 && word.value[0] == '-'
	if a.pending {
		a.pending = false
		if !dashed || word.quoted || word.literal {
			if a.secretNext {
				a.hide(word, 0)
			}
			return true
		}
	}
	if dashed {
		a.readOption(word)
		return true
	}
	if a.tool.subcommand != "" && string(word.value) == a.tool.subcommand {
		a.loggedIn = true
	}
	return !a.tool.optionsFirst || !startsProgramName(word.value)
}

func startsProgramName(word []byte) bool {
	return len(word) > 0 && (isASCIILetter(word[0]) || word[0] == '/' || word[0] == '.')
}

func (a *commandArgs) readOption(word commandWord) {
	if a.tool.subcommand != "" && !a.loggedIn {
		return
	}
	name, _, glued := bytes.Cut(word.value, []byte("="))
	a.option = string(name)
	switch {
	case slices.Contains(a.tool.longWords, string(name)):
	case slices.Contains(a.tool.secretLong, string(name)):
		a.longOption(word, len(name), glued)
	case len(word.value) > 1 && word.value[1] != '-':
		a.shortOptions(word)
	}
}

func (a *commandArgs) longOption(word commandWord, nameLength int, glued bool) {
	if glued {
		a.hide(word, nameLength+1)
		return
	}
	a.pending, a.secretNext = true, true
}

func (a *commandArgs) shortOptions(word commandWord) {
	value := word.value
	for i := 1; i < len(value); i++ {
		letter, rest := value[i], i+1
		switch {
		case containsByte(a.tool.secretShort, letter):
			if rest < len(value) && value[rest] == '=' {
				rest++
			}
			if rest < len(value) || word.quoted {
				a.hide(word, rest)
			} else if !a.tool.gluedOnly {
				a.pending, a.secretNext = true, true
			}
			return
		case containsByte(a.tool.valuedShort, letter):
			a.pending, a.secretNext = rest == len(value), false
			return
		case !containsByte(a.tool.flags, letter):
			return
		}
	}
}

func (a *commandArgs) hide(word commandWord, from int) {
	if a.prose && !a.tool.proseValue(a.option, word.value[min(from, len(word.value)):]) {
		return
	}
	from, ok := a.passwordStart(word.value, from)
	if !ok || from >= len(word.value) {
		return
	}
	start, end := word.from[from], word.to[len(word.to)-1]
	if lineBreak := strings.IndexAny(a.text[start:end], lineBreaks); lineBreak >= 0 {
		end = start + lineBreak
	}
	if end > start {
		a.spans = append(a.spans, textSpan{start, end})
	}
}

func (a *commandArgs) passwordStart(value []byte, from int) (int, bool) {
	rest := value[min(from, len(value)):]
	if prefix := a.tool.valuePrefix; prefix != "" {
		return from + len(prefix), bytes.HasPrefix(rest, []byte(prefix))
	}
	if a.tool.passwordAfter == 0 {
		return from, true
	}
	at := bytes.IndexByte(rest, a.tool.passwordAfter)
	if at < 0 || bytes.HasPrefix(rest[at+1:], []byte("//")) {
		return from, false
	}
	return from + at + 1, true
}

func isProseWord(word commandWord) bool {
	if word.quoted {
		return false
	}
	bare := bytes.TrimRight(bytes.TrimLeft(word.value, "("), ".,:!?)")
	return len(bare) > 0 && bytes.IndexFunc(bare, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsMark(r) && r != '\'' }) < 0
}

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
	spans      []textSpan
}

func (a *commandArgs) take(word commandWord) bool {
	dashed := len(word.value) > 0 && word.value[0] == '-'
	if a.pending {
		a.pending = false
		if !dashed || word.quoted {
			if a.secretNext {
				a.hide(word, 0)
			}
			return true
		}
	}
	if dashed {
		a.option(word)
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

func (a *commandArgs) option(word commandWord) {
	if a.tool.subcommand != "" && !a.loggedIn {
		return
	}
	if len(word.value) > 1 && word.value[1] == '-' {
		a.longOption(word)
		return
	}
	a.shortOptions(word)
}

func (a *commandArgs) longOption(word commandWord) {
	name, _, glued := bytes.Cut(word.value, []byte("="))
	if !slices.Contains(a.tool.secretLong, string(name)) {
		return
	}
	if glued {
		a.hide(word, len(name)+1)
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
		}
	}
}

func (a *commandArgs) hide(word commandWord, from int) {
	if a.tool.userPassword {
		colon := slices.Index(word.value[min(from, len(word.value)):], ':')
		if colon < 0 || strings.HasPrefix(string(word.value[from+colon+1:]), "//") {
			return
		}
		from += colon + 1
	}
	if from >= len(word.value) {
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

func isProseWord(word commandWord) bool {
	if word.quoted {
		return false
	}
	bare := bytes.TrimRight(bytes.TrimLeft(word.value, "("), ".,:!?)")
	return len(bare) > 0 && bytes.IndexFunc(bare, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsMark(r) && r != '\'' }) < 0
}

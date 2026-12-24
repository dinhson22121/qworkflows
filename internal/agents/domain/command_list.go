package domain

import "strings"

type listCommand struct {
	source    commandSource
	start     int
	pos       int
	confirmed bool
}

func listCommandAt(text string, hit commandHit, enclosing byte) (listCommand, bool) {
	start := hit.start
	for start > 0 && (isNameByte(text[start-1]) || text[start-1] == '/' || text[start-1] == '.') {
		start--
	}
	if start == 0 || (text[start-1] != '"' && text[start-1] != '\'') {
		return listCommand{}, false
	}
	quote, rest := text[start-1], text[hit.end:]
	start--
	list := listCommand{source: commandSource{text: text}, pos: hit.end + 1}
	switch {
	case quote == '"' && strings.HasPrefix(rest, `\"`):
		list.source.enclosing, list.pos = '"', hit.end+2
		start = max(start-1, 0)
	case rest == "" || rest[0] != quote:
		return listCommand{}, false
	case quote == '\'' && enclosing == '"':
		list.source.enclosing = '"'
	}
	list.start = start
	separator, ok := list.lexer(hit).skipListBlanks()
	list.confirmed = ok && separator.c == ','
	return list, !ok || list.confirmed
}

func (c listCommand) lexer(hit commandHit) *wordLexer {
	soft := hit.start + maxCommandBytes
	return &wordLexer{commandSource: c.source, pos: c.pos, soft: soft, hard: soft + maxWordOverrun}
}

func (l *wordLexer) skipListBlanks() (commandUnit, bool) {
	for l.pos < l.soft {
		u, ok := l.unit(l.pos)
		switch {
		case !ok:
			return u, false
		case isBlankByte(u.c):
			l.pos = u.end
		case u.c == '#':
			l.skipLine()
		case u.c == escapeChar:
			next, ok := l.unit(u.end)
			if !ok {
				return u, false
			}
			if !isBlankByte(next.c) && !containsByte("nrt", next.c) {
				return u, true
			}
			l.pos = next.end
		default:
			return u, true
		}
	}
	return commandUnit{start: l.pos, end: l.pos}, false
}

func (l *wordLexer) skipLine() {
	for u, ok := l.unit(l.pos); ok && u.c != '\n'; u, ok = l.unit(l.pos) {
		l.pos = u.end
	}
}

func (l *wordLexer) element(word *commandWord, first commandUnit) {
	word.reset()
	switch {
	case first.c == '"' || first.c == '\'':
		l.quoteUntil(word, first, false)
	case first.c == escapeChar:
		if next, ok := l.unit(first.end); ok && isQuoteByte(next.c) {
			l.quoteUntil(word, next, true)
		} else {
			l.pos = first.end
		}
	default:
		l.skipBareElement(first)
	}
	word.quoted, word.complete = false, true
}

func (l *wordLexer) skipBareElement(u commandUnit) {
	for ok := true; ok && !isBlankByte(u.c) && !containsByte(",])", u.c); u, ok = l.unit(l.pos) {
		l.pos = u.end
	}
}

func readList(list listCommand, hit commandHit) ([]textSpan, bool) {
	lexer := list.lexer(hit)
	args := commandArgs{tool: hit.tool, text: list.source.text}
	var word commandWord
	for {
		separator, ok := lexer.skipListBlanks()
		if !ok || separator.c != ',' {
			return args.spans, !ok && separator.end >= len(args.text)
		}
		lexer.pos = separator.end
		first, ok := lexer.skipListBlanks()
		if !ok || first.c == ']' || first.c == ')' {
			return args.spans, !ok && first.end >= len(args.text)
		}
		lexer.element(&word, first)
		if len(word.value) == 0 {
			args.pending = false
		} else if !args.take(word) {
			return args.spans, false
		}
	}
}

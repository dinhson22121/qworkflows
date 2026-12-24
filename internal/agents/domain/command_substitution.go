package domain

import (
	"unicode"
	"unicode/utf8"
)

const maxNesting = 8

func (l *wordLexer) tickSpan(word *commandWord, open commandUnit) {
	word.add(open)
	l.pos = open.end
	for u, ok := l.unit(l.pos); ok && u.c != '\n'; u, ok = l.unit(l.pos) {
		word.add(u)
		l.pos = u.end
		if u.c == escapeChar {
			l.keepNext(word)
		}
		if u.c == '`' {
			return
		}
	}
}

func (l *wordLexer) opensSubstitution(u commandUnit) bool {
	if u.c != '$' && u.c != '<' {
		return false
	}
	next, ok := l.unit(u.end)
	return ok && next.c == '('
}

func (l *wordLexer) substitution(word *commandWord, open commandUnit) {
	word.add(open)
	l.pos = open.end
	depth := 0
	for u, ok := l.unit(l.pos); ok; u, ok = l.unit(l.pos) {
		if u.c == '\n' && l.blankLineAfter(u.end) {
			return
		}
		if u.c == '"' || u.c == '\'' {
			l.depth += depth
			l.quoteUntil(word, u, false)
			l.depth -= depth
			continue
		}
		word.add(u)
		l.pos = u.end
		switch u.c {
		case escapeChar:
			l.keepNext(word)
		case '(':
			if depth++; depth+l.depth > maxNesting {
				l.exhaust()
				return
			}
		case ')':
			if depth--; depth == 0 {
				return
			}
		}
	}
}

func (l *wordLexer) keepNext(word *commandWord) {
	if u, ok := l.unit(l.pos); ok {
		word.add(u)
		l.pos = u.end
	}
}

func (l *wordLexer) exhaust() {
	if l.budget != nil {
		*l.budget = -1
	}
}

func (l *wordLexer) blankLineAfter(pos int) bool {
	for u, ok := l.unit(pos); ok; u, ok = l.unit(u.end) {
		if u.c != ' ' && u.c != '\t' && u.c != '\r' {
			return u.c == '\n'
		}
	}
	return false
}

func isApostrophe(text string, at int, opening bool) bool {
	before, _ := utf8.DecodeLastRuneInString(text[:at])
	if !unicode.IsLetter(before) {
		return false
	}
	after, width := utf8.DecodeRuneInString(text[at+1:])
	if unicode.IsLetter(after) {
		return true
	}
	return opening && (before == 's' || before == 'S') && (width == 0 || unicode.IsSpace(after) || unicode.IsPunct(after))
}

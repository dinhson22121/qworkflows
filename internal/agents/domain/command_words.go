package domain

import "strings"

type commandWord struct {
	value    []byte
	from     []int
	to       []int
	quoted   bool
	literal  bool
	complete bool
}

func (w *commandWord) reset() {
	*w = commandWord{value: w.value[:0], from: w.from[:0], to: w.to[:0]}
}

func (w *commandWord) add(u commandUnit) {
	w.value = append(w.value, u.c)
	w.from = append(w.from, u.start)
	w.to = append(w.to, u.end)
}

type wordLexer struct {
	commandSource
	pos    int
	soft   int
	hard   int
	budget *int
	depth  int
}

func (l *wordLexer) unit(pos int) (commandUnit, bool) {
	if pos >= l.hard || l.spent() {
		return commandUnit{start: pos, end: pos}, false
	}
	return l.at(pos)
}

func (l *wordLexer) spent() bool {
	if l.budget == nil {
		return false
	}
	*l.budget--
	return *l.budget < 0
}

func (l *wordLexer) skipBlanks() (commandUnit, bool) {
	for l.pos < l.soft {
		u, ok := l.unit(l.pos)
		switch {
		case !ok:
			return u, false
		case u.c == ' ' || u.c == '\t' || u.c == '\r':
			l.pos = u.end
		case u.c == escapeChar:
			next, joined := l.continuation(u)
			if !joined {
				return u, true
			}
			l.pos = next
		default:
			return u, true
		}
	}
	return commandUnit{start: l.pos}, false
}

func (l *wordLexer) next(word *commandWord) bool {
	word.reset()
	u, more := l.skipBlanks()
	if !more || u.c == '\n' || l.separates(u) || l.closesEnclosure(u) || l.closesWrapper(u) {
		return false
	}
	for more && !isBlankByte(u.c) && !l.separates(u) {
		switch {
		case u.c == '`':
			l.tickSpan(word, u)
		case l.opensSubstitution(u):
			l.substitution(word, u)
		case u.c == escapeChar:
			l.escapedRune(word, u)
		case u.c == '"' || u.c == '\'':
			if (l.closesEnclosure(u) || l.closesWrapper(u)) && len(word.value) > 0 {
				word.complete = true
				return true
			}
			l.quote(word, u)
		default:
			word.add(u)
			l.pos = u.end
		}
		u, more = l.unit(l.pos)
	}
	word.complete = more
	return true
}

func (l *wordLexer) escapedRune(word *commandWord, backslash commandUnit) {
	next, ok := l.unit(backslash.end)
	if !ok {
		l.pos = len(l.text)
		return
	}
	if end, joined := l.continuation(backslash); joined {
		l.pos = end
		return
	}
	if (next.c == '"' || next.c == '\'') && opensQuote(word) {
		l.quoteUntil(word, next, true)
		return
	}
	word.add(next)
	l.pos = next.end
}

func opensQuote(word *commandWord) bool {
	if len(word.value) == 0 || word.value[0] == '-' {
		return true
	}
	last := word.value[len(word.value)-1]
	return last == '=' || last == ':'
}

func (l *wordLexer) quote(word *commandWord, u commandUnit) {
	if u.c == '\'' && len(word.value) > 0 && word.value[0] != '-' && isApostrophe(l.text, u.start, true) {
		word.add(u)
		l.pos = u.end
		return
	}
	l.quoteUntil(word, u, false)
}

func isASCIILetter(c byte) bool {
	return c|0x20 >= 'a' && c|0x20 <= 'z'
}

func (l *wordLexer) quoteUntil(word *commandWord, open commandUnit, escaped bool) {
	word.quoted = true
	l.pos = open.end
	for {
		u, ok := l.unit(l.pos)
		if !ok {
			return
		}
		if u.c == '\n' && l.blankLineAfter(u.end) {
			return
		}
		if open.c == '\'' && l.endsDocumentString(u) {
			return
		}
		if open.c == '"' && l.opensSubstitution(u) {
			l.substitution(word, u)
			continue
		}
		l.pos = u.end
		if !escaped && u.c == open.c {
			return
		}
		if u.c != escapeChar || (!escaped && open.c != '"') {
			word.add(u)
			continue
		}
		next, ok := l.unit(u.end)
		if escaped && ok && next.c == open.c {
			l.pos = next.end
			return
		}
		l.escapeInQuote(word, u, next, ok)
	}
}

func (l *wordLexer) endsDocumentString(u commandUnit) bool {
	if l.enclosing != '"' || u.c != '"' || u.escaped {
		return false
	}
	rest := l.text[u.end:]
	return strings.HasPrefix(rest, "}") || strings.HasPrefix(rest, "]") || strings.HasPrefix(rest, `,"`)
}

func (l *wordLexer) escapeInQuote(word *commandWord, backslash, next commandUnit, ok bool) {
	if !ok {
		return
	}
	if end, joined := l.continuation(backslash); joined {
		l.pos = end
		return
	}
	if !containsByte("\"\\$`", next.c) {
		word.add(backslash)
	}
	word.add(next)
	l.pos = next.end
}

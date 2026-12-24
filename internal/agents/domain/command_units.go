package domain

import "strings"

const jsonEscapes = `n` + `r` + `t` + `"` + `\`

var jsonDecoded = [len(jsonEscapes)]byte{'\n', '\r', '\t', '"', '\\'}

type commandUnit struct {
	c       byte
	start   int
	end     int
	escaped bool
}

type commandSource struct {
	text      string
	enclosing byte
	inTicks   bool
	inParens  bool
	wrapper   byte
}

func (s commandSource) at(pos int) (commandUnit, bool) {
	if pos >= len(s.text) {
		return commandUnit{start: len(s.text), end: len(s.text)}, false
	}
	c := s.text[pos]
	if s.enclosing != '"' || c != escapeChar {
		return commandUnit{c: c, start: pos, end: pos + 1}, true
	}
	if pos+1 >= len(s.text) {
		return commandUnit{start: pos, end: len(s.text)}, false
	}
	for i := range len(jsonEscapes) {
		if jsonEscapes[i] == s.text[pos+1] {
			return commandUnit{c: jsonDecoded[i], start: pos, end: pos + 2, escaped: true}, true
		}
	}
	return commandUnit{c: c, start: pos, end: pos + 1}, true
}

var encodedContinuations = []string{`\\\n`, `\\\r\n`}

func (s commandSource) continuation(backslash commandUnit) (int, bool) {
	for _, encoded := range encodedContinuations {
		if s.enclosing != '"' && strings.HasPrefix(s.text[backslash.start:], encoded) {
			return backslash.start + len(encoded), true
		}
	}
	next, ok := s.at(backslash.end)
	if !ok {
		return len(s.text), true
	}
	if next.c == '\r' {
		if next, ok = s.at(next.end); !ok {
			return len(s.text), true
		}
	}
	return next.end, next.c == '\n'
}

const closerFollowers = ",}]);:.|> \t\r\n\\"

func (s commandSource) closesEnclosure(u commandUnit) bool {
	if s.enclosing == 0 || u.escaped || u.c != s.enclosing {
		return false
	}
	return u.end >= len(s.text) || containsByte(closerFollowers, s.text[u.end])
}

func (s commandSource) closesWrapper(u commandUnit) bool {
	return s.wrapper != 0 && u.c == s.wrapper && (u.end >= len(s.text) || containsByte(closerFollowers, s.text[u.end]) || (u.escaped && s.text[u.end] == '"'))
}

func (s commandSource) separates(u commandUnit) bool {
	if u.c == '`' {
		return s.inTicks
	}
	if u.c == ')' && s.inParens {
		return true
	}
	if !containsByte(";|&)", u.c) {
		return false
	}
	if u.start > 0 && isBlankByte(s.text[u.start-1]) {
		return true
	}
	next, ok := s.at(u.end)
	return !ok || isBlankByte(next.c) || next.c == u.c || isQuoteByte(next.c)
}

func isBlankByte(c byte) bool {
	return c == ' ' || c == '\t' || c == '\r' || c == '\n'
}

func containsByte(set string, c byte) bool {
	for i := range len(set) {
		if set[i] == c {
			return true
		}
	}
	return false
}

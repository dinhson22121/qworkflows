package domain

import (
	"cmp"
	"slices"
	"strings"
)

const (
	maxCommandBytes = 2048
	maxWordOverrun  = 2048
	proseWordLimit  = 6
	windowsSuffix   = ".exe"
)

type commandHit struct {
	tool       *commandTool
	start, end int
}

type commandScan struct {
	spans     []textSpan
	open      bool
	openStart int
}

func OpenCommand(text string) (int, bool) {
	scan := scanCommands(text)
	return scan.openStart, scan.open
}

func redactCommandSecrets(text string) string {
	spans := scanCommands(text).spans
	if len(spans) == 0 {
		return text
	}
	slices.SortFunc(spans, func(a, b textSpan) int { return cmp.Compare(a.start, b.start) })
	var b strings.Builder
	last := 0
	for _, span := range spans {
		if span.start < last {
			continue
		}
		b.WriteString(text[last:span.start])
		b.WriteString(RedactedMarker)
		last = span.end
	}
	b.WriteString(text[last:])
	return b.String()
}

type commandSite struct {
	hit       commandHit
	enclosing byte
	quoteAt   int
	list      listCommand
	isList    bool
}

func scanCommands(text string) commandScan {
	var scan commandScan
	sites := commandSites(text)
	nextList := len(text) + maxCommandBytes + maxWordOverrun
	for i := len(sites) - 1; i >= 0; i-- {
		spans, start, open := readSite(text, sites[i], nextList)
		scan.spans = append(scan.spans, spans...)
		if open && (!scan.open || start < scan.openStart) {
			scan.open, scan.openStart = true, start
		}
		if sites[i].list.confirmed {
			nextList = sites[i].list.start
		}
	}
	return scan
}

func commandSites(text string) []commandSite {
	quotes := quoteTracker{text: text}
	hits := commandHits(text)
	sites := make([]commandSite, len(hits))
	for i, hit := range hits {
		enclosing, quoteAt := quotes.advance(hit.start)
		list, isList := listCommandAt(text, hit, enclosing)
		sites[i] = commandSite{hit, enclosing, quoteAt, list, isList}
	}
	return sites
}

func readSite(text string, site commandSite, stop int) (spans []textSpan, start int, open bool) {
	if site.isList {
		spans, open = readList(site.list, site.hit)
		return spans, site.list.start, open
	}
	hit, enclosing := site.hit, site.enclosing
	if enclosing != 0 && hit.end < len(text) && text[hit.end] == enclosing {
		enclosing, hit.end = 0, hit.end+1
	}
	spans, open = readCommand(commandSource{text, enclosing}, hit, stop)
	start = hit.start
	if enclosing != 0 && start-site.quoteAt <= maxCommandBytes {
		start = site.quoteAt
	}
	return spans, start, open
}

func readCommand(source commandSource, hit commandHit, stop int) ([]textSpan, bool) {
	soft := hit.start + maxCommandBytes
	lexer := wordLexer{commandSource: source, pos: hit.end, soft: min(soft, stop), hard: min(soft+maxWordOverrun, stop)}
	args := commandArgs{tool: hit.tool, text: source.text}
	var word commandWord
	prose, repeats := 0, repeatGuard{tool: hit.tool}
	for {
		if !lexer.next(&word) {
			return args.spans, lexer.reachedEnd()
		}
		if repeats.restarts(word, args.loggedIn, source.text) || !args.take(word) {
			return args.spans, false
		}
		if !word.complete {
			return args.spans, lexer.reachedEnd()
		}
		if !isProseWord(word) {
			prose = 0
		} else if prose++; prose >= proseWordLimit {
			return args.spans, false
		}
	}
}

type repeatGuard struct {
	tool      *commandTool
	afterDash bool
	afterName bool
	asValue   int
}

func (g *repeatGuard) restarts(word commandWord, loggedIn bool, text string) bool {
	afterDash, afterName := g.afterDash, g.afterName
	g.afterDash = len(word.value) > 0 && word.value[0] == '-'
	g.afterName = endsUnquotedName(word, text) && g.tool.named(word.value)
	if loggedIn {
		return afterName && string(word.value) == g.tool.subcommand
	}
	if !g.afterName {
		return false
	}
	if !afterDash {
		return true
	}
	g.asValue++
	return g.asValue > 1
}

func endsUnquotedName(word commandWord, text string) bool {
	return word.complete && len(word.to) > 0 && !isQuoteByte(text[min(word.to[len(word.to)-1], len(text)-1)])
}

func (l *wordLexer) reachedEnd() bool {
	u, ok := l.skipBlanks()
	if !ok {
		return u.end >= len(l.text)
	}
	return u.c != '\n' && u.end >= len(l.text)
}

func commandHits(text string) []commandHit {
	var hits []commandHit
	for i := range commandTools {
		for _, name := range commandTools[i].names {
			hits = appendHits(hits, text, name, &commandTools[i])
		}
	}
	slices.SortFunc(hits, func(a, b commandHit) int { return cmp.Compare(a.start, b.start) })
	return hits
}

func appendHits(hits []commandHit, text, name string, tool *commandTool) []commandHit {
	for from := 0; ; {
		found := strings.Index(text[from:], name)
		if found < 0 {
			return hits
		}
		start := from + found
		from = start + len(name)
		end := from
		if strings.HasPrefix(text[end:], windowsSuffix) {
			end += len(windowsSuffix)
		}
		if startsWord(text, start) && endsWord(text, end) {
			hits = append(hits, commandHit{tool, start, end})
		}
	}
}

func startsWord(text string, start int) bool {
	if start == 0 || (!isNameByte(text[start-1]) && text[start-1] != '.') {
		return true
	}
	return start >= 2 && text[start-2] == escapeChar && containsByte("nrt", text[start-1])
}

func endsWord(text string, end int) bool {
	return end >= len(text) || containsByte(" \t\r\n\\\"'", text[end])
}

func isNameByte(c byte) bool {
	return isASCIILetter(c) || c >= '0' && c <= '9' || c == '-' || c == '_'
}

type quoteTracker struct {
	text      string
	pos       int
	enclosing byte
	openedAt  int
}

func (q *quoteTracker) advance(to int) (byte, int) {
	for ; q.pos < to; q.pos++ {
		switch c := q.text[q.pos]; c {
		case '\n':
			q.enclosing = 0
		case escapeChar:
			q.pos++
		case '"', '\'':
			q.toggle(c)
		}
	}
	return q.enclosing, q.openedAt
}

func (q *quoteTracker) toggle(c byte) {
	apostrophe := c == '\'' && q.pos > 0 && q.pos+1 < len(q.text) && isASCIILetter(q.text[q.pos-1]) && isASCIILetter(q.text[q.pos+1])
	switch {
	case apostrophe:
	case q.enclosing == 0:
		q.enclosing, q.openedAt = c, q.pos
	case q.enclosing == c:
		q.enclosing = 0
	}
}

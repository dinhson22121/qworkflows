package domain

import (
	"cmp"
	"slices"
	"strings"
)

const (
	maxCommandBytes   = 2048
	maxWordOverrun    = 2048
	proseWordLimit    = 6
	readsPerByte      = 16
	minReadBudget     = 1 << 16
	windowsSuffix     = ".exe"
	longValueBytes    = 64
	maxValueExtension = 1 << 16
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
	return LineState{}.Open(text)
}

func redactSpans(text string, spans []textSpan) string {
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
	hit     commandHit
	source  commandSource
	quoteAt int
	list    listCommand
	isList  bool
	inProse bool
}

type siteKey struct {
	end  int
	tool *commandTool
}

type commandReading struct {
	sites    map[siteKey]bool
	nextList int
	budget   *int
}

func scanCommands(before LineState, text string) commandScan {
	var scan commandScan
	sites := commandSites(before, text)
	budget := readsPerByte*len(text) + minReadBudget
	reading := commandReading{sites: make(map[siteKey]bool, len(sites)), nextList: len(text) + maxCommandBytes + maxWordOverrun, budget: &budget}
	for _, site := range sites {
		reading.sites[siteKey{site.hit.end, site.hit.tool}] = true
	}
	for i := len(sites) - 1; i >= 0; i-- {
		spans, start, open := reading.read(sites[i])
		if budget < 0 {
			return hideFrom(sites[0], text)
		}
		scan.spans = append(scan.spans, spans...)
		if open && (!scan.open || start < scan.openStart) {
			scan.open, scan.openStart = true, start
		}
		if sites[i].list.confirmed {
			reading.nextList = sites[i].list.start
		}
	}
	return scan
}

func hideFrom(first commandSite, text string) commandScan {
	return commandScan{spans: []textSpan{{first.hit.end, len(text)}}, open: true, openStart: first.hit.start}
}

func commandSites(before LineState, text string) []commandSite {
	quotes := before.tracker(text)
	var sites []commandSite
	for _, hit := range commandHits(text) {
		standing := standingOf(text, hit)
		if standing == notACommand {
			continue
		}
		enclosing, quoteAt := quotes.advance(hit.start)
		list, isList := listCommandAt(text, hit, enclosing)
		source := commandSource{text: text, enclosing: enclosing, inTicks: quotes.ticks, inParens: quotes.parens > 0, wrapper: wrapperQuote(text, hit)}
		sites = append(sites, commandSite{hit, source, quoteAt, list, isList, standing == inProse})
	}
	return sites
}

func (r commandReading) read(site commandSite) (spans []textSpan, start int, open bool) {
	if site.isList {
		spans, open = readList(site.list, site.hit, r.budget)
		return spans, site.list.start, open
	}
	hit, source, text := site.hit, site.source, site.source.text
	if source.enclosing != 0 && hit.end < len(text) && text[hit.end] == source.enclosing {
		source.enclosing, hit.end = 0, hit.end+1
	}
	spans, open = r.readCommand(source, hit, site.inProse)
	start = hit.start
	if source.enclosing != 0 && start-site.quoteAt <= maxCommandBytes {
		start = site.quoteAt
	}
	return spans, start, open
}

func (r commandReading) readCommand(source commandSource, hit commandHit, inProse bool) ([]textSpan, bool) {
	stop := r.nextList
	soft := hit.start + maxCommandBytes
	lexer := wordLexer{commandSource: source, pos: hit.end, soft: min(soft, stop), hard: min(soft+maxWordOverrun, stop), budget: r.budget}
	args := commandArgs{tool: hit.tool, text: source.text, prose: inProse}
	var word commandWord
	prose, repeats := 0, repeatGuard{tool: hit.tool, sites: r.sites}
	for {
		if !lexer.next(&word) {
			return args.spans, lexer.reachedEnd()
		}
		if !inProse {
			lexer.extendPast(word, stop)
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

func wrapperQuote(text string, hit commandHit) byte {
	start := pathStart(text, hit.start)
	if start == 0 || !isQuoteByte(text[start-1]) || wrappedInQuote(text[hit.end:], text[start-1]) {
		return 0
	}
	return text[start-1]
}

type repeatGuard struct {
	tool      *commandTool
	sites     map[siteKey]bool
	afterName bool
}

func (g *repeatGuard) restarts(word commandWord, loggedIn bool, text string) bool {
	afterName := g.afterName
	g.afterName = endsUnquotedName(word, text) && g.tool.named(word.value)
	if loggedIn {
		return afterName && string(word.value) == g.tool.subcommand
	}
	return g.afterName && g.sites[siteKey{word.to[len(word.to)-1], g.tool}]
}

func endsUnquotedName(word commandWord, text string) bool {
	return word.complete && len(word.to) > 0 && !isQuoteByte(text[min(word.to[len(word.to)-1], len(text)-1)])
}

func (l *wordLexer) extendPast(word commandWord, stop int) {
	if len(word.value) <= longValueBytes {
		return
	}
	extension := min(len(word.value), maxValueExtension)
	l.soft, l.hard = min(l.soft+extension, stop), min(l.hard+extension, stop)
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
	if isRecipeLine(text, start) {
		return true
	}
	if start == 0 || (!isNameByte(text[start-1]) && text[start-1] != '.') {
		return true
	}
	return start >= 2 && text[start-2] == escapeChar && containsByte("nrt", text[start-1])
}

func endsWord(text string, end int) bool {
	return end >= len(text) || containsByte(" \t\r\n\\\"'`", text[end])
}

func isNameByte(c byte) bool {
	return isASCIILetter(c) || c >= '0' && c <= '9' || c == '-' || c == '_'
}

type quoteTracker struct {
	text      string
	pos       int
	enclosing byte
	openedAt  int
	ticks     bool
	parens    int
}

func (q *quoteTracker) advance(to int) (byte, int) {
	for ; q.pos < to; q.pos++ {
		switch c := q.text[q.pos]; c {
		case '\n':
			q.enclosing, q.ticks, q.parens = 0, false, 0
		case escapeChar:
			if q.enclosing != '\'' {
				q.pos++
			}
		case '"', '\'':
			q.toggle(c)
		case '`':
			q.ticks = q.ticks != (q.enclosing != '\'')
		case '(':
			q.parens++
		case ')':
			q.parens = max(q.parens-1, 0)
		}
	}
	return q.enclosing, q.openedAt
}

func (q *quoteTracker) toggle(c byte) {
	switch {
	case c == '\'' && isApostrophe(q.text, q.pos, q.enclosing != '\''):
	case q.enclosing == 0:
		q.enclosing, q.openedAt = c, q.pos
	case q.enclosing == c:
		q.enclosing = 0
	}
}

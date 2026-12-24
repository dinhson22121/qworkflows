package domain

import "unicode/utf8"

const lineTailBytes = 512

type LineState struct {
	enclosing byte
	ticks     bool
	parens    int
	tail      string
}

func (s LineState) Redact(text string) string {
	return redactWith(s, text)
}

func (s LineState) Open(text string) (int, bool) {
	scan := scanCommands(s, s.tail+text)
	return max(scan.openStart-len(s.tail), 0), scan.open
}

func (s LineState) After(released string) LineState {
	all := s.tail + released
	cut := max(len(all)-lineTailBytes, 0)
	for cut < len(all) && !utf8.RuneStart(all[cut]) {
		cut++
	}
	quotes := s.tracker(all)
	quotes.advance(cut)
	return LineState{quotes.enclosing, quotes.ticks, quotes.parens, all[min(quotes.pos, len(all)):]}
}

func (s LineState) tracker(text string) quoteTracker {
	return quoteTracker{text: text, enclosing: s.enclosing, ticks: s.ticks, parens: s.parens}
}

func (s LineState) redactCommands(text string) string {
	combined := s.tail + text
	var spans []textSpan
	for _, span := range scanCommands(s, combined).spans {
		if span.end > len(s.tail) {
			spans = append(spans, textSpan{max(span.start-len(s.tail), 0), span.end - len(s.tail)})
		}
	}
	return redactSpans(text, spans)
}

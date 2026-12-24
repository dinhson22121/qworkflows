package infrastructure

import (
	"fmt"
	"testing"
)

func assistantTextLine(n int) string {
	return fmt.Sprintf(`{"type":"assistant","message":{"id":"msg-1","content":[{"type":"text","text":"block %d"}]}}`, n)
}

func TestDedupeWindowStaysBoundedUnderDistinctBlocks(t *testing.T) {
	window := newDedupeWindow()

	for n := range dedupeWindowSize * 3 {
		parseLine([]byte(assistantTextLine(n)), window)
	}

	if got := len(window.keys); got > dedupeWindowSize {
		t.Fatalf("window holds %d keys, want at most %d", got, dedupeWindowSize)
	}
}

func TestDedupeWindowStillDropsRepeatedBlock(t *testing.T) {
	window := newDedupeWindow()
	line := []byte(assistantTextLine(1))

	first := parseLine(line, window)
	second := parseLine(line, window)

	if len(first) != 1 || len(second) != 0 {
		t.Fatalf("first=%d second=%d events, want 1 and 0", len(first), len(second))
	}
}

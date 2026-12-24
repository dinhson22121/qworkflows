package application

import (
	"strings"
	"testing"
)

const proseHoldPiece = 3

func longestHoldRunes(text string) int {
	runes := []rune(text)
	held, longest := "", 0
	for start := 0; start < len(runes); start += proseHoldPiece {
		piece := string(runes[start:min(start+proseHoldPiece, len(runes))])
		_, held = splitHeld(held+piece, identityRedact)
		longest = max(longest, len([]rune(held)))
	}
	return longest
}

func TestProseWithLoginAndMysqlWordsHoldsLikeOrdinaryProse(t *testing.T) {
	ordinary := strings.Repeat("The page now loads and the notes explain it well. ", 12)
	words := strings.Repeat("The login page now loads and the mysql notes explain it well. ", 11)
	if got := len([]rune(words)); got < 600 {
		t.Fatalf("paragraph has %d runes, want at least 600", got)
	}
	if got, want := longestHoldRunes(words), longestHoldRunes(ordinary); got > want {
		t.Fatalf("longest hold with login and mysql words = %d runes, ordinary prose holds %d", got, want)
	}
}

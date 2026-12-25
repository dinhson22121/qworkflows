package web

import (
	"slices"
	"testing"
)

func TestEveryPageWithNavigationWatchesTheSession(t *testing.T) {
	for _, scripts := range [][]string{nil, {"session.js", "patch.js"}, {"patch.js", "session.js"}} {
		got := Page{Scripts: scripts}.WithNav("").Scripts

		count := 0
		for _, script := range got {
			if script == "session.js" {
				count++
			}
		}
		if count != 1 || got[0] != "session.js" || !slices.Contains(got, "stream.js") {
			t.Fatalf("%v became %v", scripts, got)
		}
	}
}

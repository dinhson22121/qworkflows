package api

import (
	"strconv"
	"testing"
)

func TestDelegatingTagStaysInsideItsColumn(t *testing.T) {
	const margin = 4.0
	layouts := map[string]int{"one lead": 1, "two leads": 2, "forty leads": 40}
	for name, total := range layouts {
		for _, text := range []string{"Đang giao việc", "Delegating"} {
			shapes := make([]graphLeadShape, total)
			for index := range shapes {
				shapes[index] = graphLeadShape{Subagents: 1, Delegating: true}
			}
			for index, point := range layoutGraph(shapes).Delegating {
				tag := delegatingTag(text, point)
				left, _ := strconv.ParseFloat(tag.RectX, 64)
				width, _ := strconv.ParseFloat(tag.RectW, 64)
				centre, _ := strconv.ParseFloat(tag.X, 64)
				rightColumn := total > 1 && index%graphColumns == 1
				low, high := margin, graphGutterX-margin
				if rightColumn {
					low, high = graphGutterX+margin, graphCanvasWidth-margin
				}
				if left < low || left+width > high {
					t.Errorf("%s %q lead %d: %v..%v outside %v..%v", name, text, index, left, left+width, low, high)
				}
				if centre < left+width/2-0.1 || centre > left+width/2+0.1 {
					t.Errorf("%s %q lead %d: text centre %v not in the middle of the tag", name, text, index, centre)
				}
			}
		}
	}
}

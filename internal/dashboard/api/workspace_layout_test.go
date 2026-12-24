package api

import (
	"strings"
	"testing"
)

type box struct {
	x1, y1, x2, y2 float64
}

func boxOf(rect graphRect) box {
	return box{rect.X, rect.Y, rect.X + rect.W, rect.Y + rect.H}
}

func (b box) overlaps(other box) bool {
	return b.x1 < other.x2 && other.x1 < b.x2 && b.y1 < other.y2 && other.y1 < b.y2
}

func (b box) inside(width, height float64) bool {
	return b.x1 >= 0 && b.y1 >= 0 && b.x2 <= width && b.y2 <= height
}

func nodeBoxes(layout graphLayout) []box {
	boxes := []box{boxOf(layout.Root)}
	for _, lead := range layout.Leads {
		boxes = append(boxes, boxOf(lead))
	}
	for _, children := range layout.Children {
		for _, child := range children {
			boxes = append(boxes, boxOf(child))
		}
	}
	return boxes
}

func TestLayoutGraphNeverOverlapsOrLeavesCanvasForOneToFourLeads(t *testing.T) {
	for leads := 1; leads <= 4; leads++ {
		for total := 0; total <= maxGraphNodesForTest; total++ {
			shapes := spreadSubagents(leads, total)

			layout := layoutGraph(shapes)

			boxes := nodeBoxes(layout)
			for index, b := range boxes {
				if !b.inside(layout.Width, layout.Height) {
					t.Fatalf("leads=%d subagents=%d: node %d %+v outside %vx%v", leads, total, index, b, layout.Width, layout.Height)
				}
				for other := index + 1; other < len(boxes); other++ {
					if b.overlaps(boxes[other]) {
						t.Fatalf("leads=%d subagents=%d: nodes %d and %d overlap", leads, total, index, other)
					}
				}
			}
		}
	}
}

const maxGraphNodesForTest = 12

func spreadSubagents(leads, total int) []graphLeadShape {
	shapes := make([]graphLeadShape, leads)
	for index := range total {
		shapes[index%leads].Subagents++
	}
	for index := range shapes {
		shapes[index].Delegating = shapes[index].Subagents > 0
	}
	return shapes
}

func TestLayoutGraphStacksSubagentsBesideATrunkWithAnArrowEach(t *testing.T) {
	layout := layoutGraph([]graphLeadShape{{Subagents: 3, Delegating: true}})
	lead := layout.Leads[0]

	for index, child := range layout.Children[0] {
		if child.W != graphChildWidth {
			t.Fatalf("child %d width = %v, want %v", index, child.W, graphChildWidth)
		}
		if child.X <= lead.X {
			t.Fatalf("child %d x = %v, want indented from lead x %v", index, child.X, lead.X)
		}
		if index > 0 && child.Y <= layout.Children[0][index-1].Y {
			t.Fatalf("child %d not below child %d", index, index-1)
		}
	}
	branches := 0
	for _, path := range layout.Paths {
		if strings.Contains(path, " H") {
			branches++
		}
	}
	if branches < len(layout.Children[0]) {
		t.Fatalf("branches = %d, want one per subagent: %v", branches, layout.Paths)
	}
}

func TestLayoutGraphPlacesLeadsInTwoColumnsAroundTheGutter(t *testing.T) {
	layout := layoutGraph([]graphLeadShape{{}, {}, {}})

	if layout.Leads[0].X+layout.Leads[0].W/2 != graphSideCentreX || layout.Leads[1].X+layout.Leads[1].W/2 != graphRightCentreX {
		t.Fatalf("first row centres = %v, %v", layout.Leads[0], layout.Leads[1])
	}
	if layout.Leads[2].Y <= layout.Leads[0].Y {
		t.Fatalf("third lead must sit on a second row: %+v", layout.Leads[2])
	}
}

func TestLayoutGraphSingleLeadIsCentred(t *testing.T) {
	layout := layoutGraph([]graphLeadShape{{}})

	if centre := layout.Leads[0].X + layout.Leads[0].W/2; centre != graphGutterX {
		t.Fatalf("centre = %v, want %v", centre, graphGutterX)
	}
}

func TestLayoutGraphAddsDelegatingLabelOnlyForDelegatingLeads(t *testing.T) {
	layout := layoutGraph([]graphLeadShape{{Subagents: 1, Delegating: true}, {Subagents: 1}})

	if len(layout.Delegating) != 1 || layout.Delegating[0].X != graphSideCentreX-graphTrunkOffset {
		t.Fatalf("delegating = %+v", layout.Delegating)
	}
}

func TestLayoutGraphEmptyHasOnlyTheRoot(t *testing.T) {
	layout := layoutGraph(nil)

	if len(layout.Leads) != 0 || len(layout.Paths) != 0 || layout.Height != graphRootHeight+graphPad {
		t.Fatalf("layout = %+v", layout)
	}
}

func TestFormatCoordRoundsToOneDecimal(t *testing.T) {
	if got := formatCoord(12.345); got != "12.3" {
		t.Errorf("formatCoord = %q", got)
	}
}

func TestLayoutGraphRowsGrowDownwardWithoutSharingSpace(t *testing.T) {
	layout := layoutGraph([]graphLeadShape{{Subagents: 3}, {Subagents: 3}, {Subagents: 3}, {Subagents: 3}})

	if layout.Leads[2].Y <= layout.Children[0][2].Y+graphChildHeight {
		t.Fatalf("second row lead %v starts before first row subagents end", layout.Leads[2].Y)
	}
	if len(layout.Paths) == 0 {
		t.Fatal("no paths drawn")
	}
}

package api

import (
	"math"
	"strconv"
)

const (
	graphCanvasWidth  = 380.0
	graphGutterX      = graphCanvasWidth / 2
	graphSideCentreX  = 95.0
	graphRightCentreX = 285.0
	graphRootWidth    = 170.0
	graphRootHeight   = 40.0
	graphNodeWidth    = 150.0
	graphLeadHeight   = 70.0
	graphChildWidth   = 116.0
	graphChildHeight  = 64.0
	graphChildPitch   = 74.0
	graphTrunkOffset  = 52.0
	graphChildShift   = 22.0
	graphBusGap       = 20.0
	graphBusDrop      = 14.0
	graphLabelGap     = 26.0
	graphArrowSize    = 4.0
	graphArrowLength  = 6.0
	graphPad          = 8.0
	graphColumns      = 2
	coordRound        = 10.0
	coordPrecision    = 1
)

type graphRect struct {
	X, Y, W, H float64
}

type graphLeadShape struct {
	Subagents  int
	Delegating bool
}

type graphPoint struct {
	X, Y float64
}

type graphLayout struct {
	Width, Height float64
	Root          graphRect
	Leads         []graphRect
	Children      [][]graphRect
	Paths         []string
	Delegating    []graphPoint
}

func layoutGraph(leads []graphLeadShape) graphLayout {
	layout := graphLayout{
		Width:    graphCanvasWidth,
		Root:     graphRect{X: graphGutterX - graphRootWidth/2, W: graphRootWidth, H: graphRootHeight},
		Height:   graphRootHeight + graphPad,
		Leads:    make([]graphRect, 0, len(leads)),
		Children: make([][]graphRect, 0, len(leads)),
	}
	busY := graphRootHeight + graphBusGap
	lastBusY := busY
	for start := 0; start < len(leads); start += graphColumns {
		row := leads[start:min(start+graphColumns, len(leads))]
		rowEnd := busY + graphBusDrop + graphLeadHeight
		for column, lead := range row {
			rowEnd = max(rowEnd, layoutLead(&layout, lead, leadCentre(len(leads), column), busY))
		}
		lastBusY = busY
		busY = rowEnd + graphBusGap
		layout.Height = rowEnd + graphPad
	}
	if len(leads) > 0 {
		layout.Paths = append(layout.Paths, trunkPath(graphGutterX, graphRootHeight, lastBusY))
	}
	return layout
}

func leadCentre(total, column int) float64 {
	switch {
	case total == 1:
		return graphGutterX
	case column == 0:
		return graphSideCentreX
	default:
		return graphRightCentreX
	}
}

func layoutLead(layout *graphLayout, lead graphLeadShape, cx, busY float64) float64 {
	leadTop := busY + graphBusDrop
	leadBottom := leadTop + graphLeadHeight
	layout.Leads = append(layout.Leads, rectAt(cx, leadTop, graphNodeWidth, graphLeadHeight))
	layout.Paths = append(layout.Paths, busPath(busY, cx, leadTop))
	bottom := leadBottom
	children := make([]graphRect, 0, lead.Subagents)
	if lead.Subagents > 0 {
		trunkX := cx - graphTrunkOffset
		childCX := cx + graphChildShift
		firstTop := leadBottom + graphLabelGap
		for index := range lead.Subagents {
			top := firstTop + float64(index)*graphChildPitch
			children = append(children, rectAt(childCX, top, graphChildWidth, graphChildHeight))
			layout.Paths = append(layout.Paths, branchPath(trunkX, top+graphChildHeight/2, childCX-graphChildWidth/2))
		}
		lastMid := firstTop + float64(lead.Subagents-1)*graphChildPitch + graphChildHeight/2
		layout.Paths = append(layout.Paths, trunkPath(trunkX, leadBottom, lastMid))
		bottom = lastMid + graphChildHeight/2
	}
	layout.Children = append(layout.Children, children)
	if lead.Delegating {
		layout.Delegating = append(layout.Delegating, graphPoint{X: cx - graphTrunkOffset, Y: leadBottom + graphLabelGap/2})
	}
	return bottom
}

func rectAt(cx, top, width, height float64) graphRect {
	return graphRect{X: cx - width/2, Y: top, W: width, H: height}
}

func busPath(busY, cx, leadTop float64) string {
	return "M" + formatCoord(graphGutterX) + " " + formatCoord(busY) +
		" H" + formatCoord(cx) + " V" + formatCoord(leadTop) + " " + arrowHead(cx, leadTop)
}

func branchPath(fromX, y, toX float64) string {
	return "M" + formatCoord(fromX) + " " + formatCoord(y) +
		" H" + formatCoord(toX-graphArrowLength) + " " + rightArrowHead(toX, y)
}

func rightArrowHead(x, y float64) string {
	return "M" + formatCoord(x-graphArrowLength) + " " + formatCoord(y-graphArrowSize) +
		" L" + formatCoord(x) + " " + formatCoord(y) +
		" L" + formatCoord(x-graphArrowLength) + " " + formatCoord(y+graphArrowSize)
}

func arrowHead(x, y float64) string {
	return "M" + formatCoord(x-graphArrowSize) + " " + formatCoord(y-graphArrowLength) +
		" L" + formatCoord(x) + " " + formatCoord(y) +
		" L" + formatCoord(x+graphArrowSize) + " " + formatCoord(y-graphArrowLength)
}

func trunkPath(x, from, to float64) string {
	return "M" + formatCoord(x) + " " + formatCoord(from) + " V" + formatCoord(to)
}

func formatCoord(value float64) string {
	rounded := math.Round(value*coordRound) / coordRound
	return strconv.FormatFloat(rounded, 'f', coordPrecision, 64)
}

package api

import (
	"math"
	"strconv"
	"unicode/utf8"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	graphCenterX        = 230.0
	graphCenterY        = 165.0
	graphRadiusX        = 165.0
	graphRadiusY        = 118.0
	graphMaxNodes       = 12
	graphDualRingMin    = 7
	graphOuterScale     = 1.16
	graphInnerScale     = 0.70
	graphStartAngle     = -math.Pi / 2
	graphBelowThreshold = 0.2
	graphPillTop        = -11.0
	graphPillPadding    = 22.0
	graphCharWidth      = 8.0
	graphLabelBaseline  = 4.0
	graphTypeBelow      = 28.0
	graphTypeAbove      = -17.0
	coordRound          = 10.0
	coordPrecision      = 1
)

type workspaceGraphView struct {
	CX        string
	CY        string
	LeadClass string
	LeadLabel string
	Nodes     []graphNodeView
}

type graphNodeView struct {
	Label     string
	Type      string
	NodeClass string
	X         string
	Y         string
	RectX     string
	RectY     string
	Width     string
	LabelY    string
	TypeY     string
}

func workspaceGraphViews(page web.Page, graph application.Graph) workspaceGraphView {
	count := min(len(graph.Nodes), graphMaxNodes)
	nodes := make([]graphNodeView, 0, count)
	for index, node := range graph.Nodes[:count] {
		nodes = append(nodes, graphNodeFor(page, index, count, node))
	}
	return workspaceGraphView{
		CX:        formatCoord(graphCenterX),
		CY:        formatCoord(graphCenterY),
		LeadClass: strokeClass(graph.LeadFamily),
		LeadLabel: page.T(wsKeyGraphLead),
		Nodes:     nodes,
	}
}

func graphNodeFor(page web.Page, index, count int, node application.GraphNode) graphNodeView {
	x, y, sine := placeNode(index, count)
	label := typeLabel(page, node.Type)
	width := pillWidth(label)
	typeY := graphTypeAbove
	if sine > graphBelowThreshold {
		typeY = graphTypeBelow
	}
	return graphNodeView{
		Label:     label,
		Type:      nodeActivity(page, node),
		NodeClass: strokeClass(node.Family),
		X:         formatCoord(x),
		Y:         formatCoord(y),
		RectX:     formatCoord(x - width/2),
		RectY:     formatCoord(y + graphPillTop),
		Width:     formatCoord(width),
		LabelY:    formatCoord(y + graphLabelBaseline),
		TypeY:     formatCoord(y + typeY),
	}
}

func nodeActivity(page web.Page, node application.GraphNode) string {
	if !node.Running {
		return page.T(keyStatusFinished)
	}
	return page.T(keyActivityPrefix + node.Activity.Kind)
}

func placeNode(index, count int) (x, y, sine float64) {
	x, y, sine = placeOnRing(index, count)
	if count >= graphDualRingMin {
		scale := graphOuterScale
		if index%2 == 1 {
			scale = graphInnerScale
		}
		x = graphCenterX + (x-graphCenterX)*scale
		y = graphCenterY + (y-graphCenterY)*scale
	}
	return x, y, sine
}

func placeOnRing(index, count int) (x, y, sine float64) {
	angle := graphStartAngle + float64(index)/float64(count)*2*math.Pi
	sine = math.Sin(angle)
	return graphCenterX + graphRadiusX*math.Cos(angle), graphCenterY + graphRadiusY*sine, sine
}

func pillWidth(label string) float64 {
	return float64(utf8.RuneCountInString(label))*graphCharWidth + graphPillPadding
}

func formatCoord(value float64) string {
	rounded := math.Round(value*coordRound) / coordRound
	return strconv.FormatFloat(rounded, 'f', coordPrecision, 64)
}

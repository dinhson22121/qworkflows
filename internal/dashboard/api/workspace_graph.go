package api

import (
	"math"
	"strconv"
	"unicode/utf8"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	graphWidth         = 300.0
	graphHeight        = 440.0
	graphCenterX       = 150.0
	graphLeadYEmpty    = 210.0
	graphLeadYTop      = 38.0
	graphLeadLabelOff  = 4.0
	graphColLeft       = 76.0
	graphColRight      = 224.0
	graphRowSingleY    = 180.0
	graphRowTop        = 104.0
	graphRowBottom     = 404.0
	graphMaxRowPitch   = 74.0
	graphMaxNodes      = 12
	graphPillHeight    = 24.0
	graphPillHalfH     = 12.0
	graphPillMaxWidth  = 132.0
	graphPillMinWidth  = 64.0
	graphPillPadding   = 18.0
	graphCharWidth     = 7.2
	graphLabelBaseline = 4.0
	graphTypeOffset    = 25.0
	graphMaxLabelRunes = 14
	graphMaxTypeRunes  = 16
	coordRound         = 10.0
	coordPrecision     = 1
)

type graphBox struct {
	left, top, right, bottom float64
}

type workspaceGraphView struct {
	CX        string
	CY        string
	LeadTextY string
	LeadClass string
	LeadLabel string
	Empty     bool
	Nodes     []graphNodeView
}

type graphNodeView struct {
	Label     string
	Type      string
	Title     string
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
	cy := graphLeadYEmpty
	if count > 0 {
		cy = graphLeadYTop
	}
	nodes := make([]graphNodeView, 0, count)
	for index, node := range graph.Nodes[:count] {
		nodes = append(nodes, graphNodeFor(page, index, count, node))
	}
	return workspaceGraphView{
		CX:        formatCoord(graphCenterX),
		CY:        formatCoord(cy),
		LeadTextY: formatCoord(cy + graphLeadLabelOff),
		LeadClass: strokeClass(graph.LeadFamily),
		LeadLabel: page.T(wsKeyGraphLead),
		Empty:     count == 0,
		Nodes:     nodes,
	}
}

func graphNodeFor(page web.Page, index, count int, node application.GraphNode) graphNodeView {
	x, y := placeNode(index, count)
	fullLabel := typeLabel(page, node.Type)
	fullType := nodeActivity(page, node)
	label := truncateRunes(fullLabel, graphMaxLabelRunes)
	activity := truncateRunes(fullType, graphMaxTypeRunes)
	width := pillWidth(label)
	return graphNodeView{
		Label:     label,
		Type:      activity,
		Title:     fullLabel + " · " + fullType,
		NodeClass: strokeClass(node.Family),
		X:         formatCoord(x),
		Y:         formatCoord(y),
		RectX:     formatCoord(x - width/2),
		RectY:     formatCoord(y - graphPillHalfH),
		Width:     formatCoord(width),
		LabelY:    formatCoord(y + graphLabelBaseline),
		TypeY:     formatCoord(y + graphTypeOffset),
	}
}

func nodeActivity(page web.Page, node application.GraphNode) string {
	if !node.Running {
		return page.T(keyStatusFinished)
	}
	return page.T(keyActivityPrefix + node.Activity.Kind)
}

func placeNode(index, count int) (x, y float64) {
	if count <= 1 {
		return graphCenterX, graphRowSingleY
	}
	rows := (count + 1) / 2
	row := index / 2
	col := index % 2
	x = graphColLeft
	if col == 1 {
		x = graphColRight
	}
	if row == rows-1 && count%2 == 1 {
		x = graphCenterX
	}
	if rows == 1 {
		return x, graphRowSingleY
	}
	span := graphRowBottom - graphRowTop
	pitch := min(graphMaxRowPitch, span/float64(rows-1))
	startY := graphRowTop + (span-pitch*float64(rows-1))/2
	return x, startY + float64(row)*pitch
}

func truncateRunes(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRunes-1]) + "…"
}

func pillWidth(label string) float64 {
	w := float64(utf8.RuneCountInString(label))*graphCharWidth + graphPillPadding
	return min(max(w, graphPillMinWidth), graphPillMaxWidth)
}

func formatCoord(value float64) string {
	rounded := math.Round(value*coordRound) / coordRound
	return strconv.FormatFloat(rounded, 'f', coordPrecision, 64)
}

package domain

import (
	"hash/fnv"
	"math"
	"slices"
	"strings"
	"time"
)

type RadarShape int

const (
	RadarWide RadarShape = iota
	RadarNarrow
)

const (
	RadarOwnerRadius = 40.0
	radarMaxCards    = 12
)

type RadarAgent struct {
	ID        string
	FirstSeen time.Time
}

type RadarLead struct {
	RadarAgent
	Subagents []RadarAgent
	Hidden    int
}

type RadarCard struct {
	ID         string
	LeadID     string
	More       int
	X, Y, W, H float64
}

type RadarLayout struct {
	Width, Height  float64
	OwnerX, OwnerY float64
	Large          bool
	Cards          []RadarCard
}

type radarCell struct{ col, row int }

type radarGrid struct {
	cols, rows, ownerRow     int
	ownerCols                []int
	homes                    []radarCell
	cardW, cardH, gapX, gapY float64
	balance                  float64
}

var radarGrids = map[RadarShape]radarGrid{
	RadarWide: {
		cols: 3, rows: 7, ownerRow: 3, ownerCols: []int{1},
		homes: []radarCell{{0, 2}, {2, 2}, {2, 4}, {0, 4}},
		cardW: 136, cardH: 78, gapX: 22, gapY: 8, balance: 0.5,
	},
	RadarNarrow: {
		cols: 2, rows: 9, ownerRow: 4, ownerCols: []int{0, 1},
		homes: []radarCell{{0, 3}, {1, 3}, {1, 5}, {0, 5}},
		cardW: 170, cardH: 78, gapX: 18, gapY: 8,
	},
}

type radarRoom struct{ width, height, cardW, cardH float64 }

var radarRooms = map[RadarShape]radarRoom{
	RadarWide:   {width: 480, height: 500, cardW: 228, cardH: 104},
	RadarNarrow: {width: 358, height: 390, cardW: 168, cardH: 104},
}

type radarBoard struct {
	grid  radarGrid
	taken map[radarCell]bool
	cards []RadarCard
	cells []radarCell
}

type radarPending struct {
	agent  RadarAgent
	leadID string
}

func LayoutRadar(shape RadarShape, leads []RadarLead) RadarLayout {
	grid := radarGrids[shape]
	ordered := slices.Clone(leads)
	slices.SortStableFunc(ordered, func(a, b RadarLead) int { return compareRadarAgents(a.RadarAgent, b.RadarAgent) })
	ordered = ordered[:min(len(ordered), len(grid.homes))]
	if radarIsSmall(ordered) {
		return radarSmall(radarRooms[shape], ordered)
	}
	board := &radarBoard{grid: grid, taken: map[radarCell]bool{}}
	homes := board.placeLeads(ordered)
	shown := radarShownSubagents(ordered)
	board.placeSubagents(ordered, shown, homes)
	for index, lead := range ordered {
		if more := lead.Hidden + len(lead.Subagents) - shown[index]; more > 0 {
			card := RadarCard{ID: lead.ID, LeadID: lead.ID, More: more}
			board.put(card, board.near(homes[lead.ID], board.cells))
		}
	}
	return board.layout(shape)
}

func (b *radarBoard) placeLeads(leads []RadarLead) map[string]radarCell {
	homes := map[string]radarCell{}
	count := len(b.grid.homes)
	for _, lead := range leads {
		start := radarHash(lead.ID) % count
		for step := range count {
			cell := b.grid.homes[(start+step)%count]
			if !b.taken[cell] {
				homes[lead.ID] = cell
				b.put(RadarCard{ID: lead.ID}, cell)
				break
			}
		}
	}
	return homes
}

func radarShownSubagents(leads []RadarLead) []int {
	shown := make([]int, len(leads))
	budget := radarMaxCards - len(leads)
	for added := true; added; {
		added = false
		for index, lead := range leads {
			if budget > 0 && shown[index] < len(lead.Subagents) {
				shown[index]++
				budget--
				added = true
			}
		}
	}
	return shown
}

func (b *radarBoard) placeSubagents(leads []RadarLead, shown []int, homes map[string]radarCell) {
	var pending []radarPending
	for index, lead := range leads {
		for _, agent := range lead.Subagents[:shown[index]] {
			pending = append(pending, radarPending{agent: agent, leadID: lead.ID})
		}
	}
	slices.SortStableFunc(pending, func(a, b radarPending) int { return compareRadarAgents(a.agent, b.agent) })
	var placed []radarCell
	for _, next := range pending {
		around := slices.Clone(placed)
		for _, lead := range leads {
			if compareRadarAgents(lead.RadarAgent, next.agent) < 0 {
				around = append(around, homes[lead.ID])
			}
		}
		cell := b.near(homes[next.leadID], around)
		b.put(RadarCard{ID: next.agent.ID, LeadID: next.leadID}, cell)
		placed = append(placed, cell)
	}
}

func (b *radarBoard) near(home radarCell, around []radarCell) radarCell {
	best, lowest := home, math.Inf(1)
	for row := range b.grid.rows {
		for col := range b.grid.cols {
			cell := radarCell{col, row}
			if b.taken[cell] || b.grid.isReserved(cell) {
				continue
			}
			cost := b.grid.distance(cell, home) + b.grid.balance*b.grid.offset(append(slices.Clone(around), cell))
			if cost < lowest {
				best, lowest = cell, cost
			}
		}
	}
	return best
}

func (b *radarBoard) put(card RadarCard, cell radarCell) {
	b.taken[cell] = true
	b.cards = append(b.cards, card)
	b.cells = append(b.cells, cell)
}

func (b *radarBoard) layout(shape RadarShape) RadarLayout {
	grid := b.grid
	first, last := 0, grid.rows-1
	if shape == RadarNarrow {
		first, last = grid.ownerRow, grid.ownerRow
		for _, cell := range b.cells {
			first, last = min(first, cell.row), max(last, cell.row)
		}
	}
	pitchX, pitchY := grid.cardW+grid.gapX, grid.cardH+grid.gapY
	layout := RadarLayout{
		Width:  float64(grid.cols)*pitchX - grid.gapX,
		Height: float64(last-first+1)*pitchY - grid.gapY,
		OwnerY: float64(grid.ownerRow-first)*pitchY + grid.cardH/2,
		Cards:  b.cards,
	}
	layout.OwnerX = layout.Width / 2
	for index, cell := range b.cells {
		card := &layout.Cards[index]
		card.X, card.Y = float64(cell.col)*pitchX, float64(cell.row-first)*pitchY
		card.W, card.H = grid.cardW, grid.cardH
	}
	return layout
}

func (g radarGrid) distance(a, b radarCell) float64 {
	return math.Hypot(float64(a.col-b.col)*(g.cardW+g.gapX), float64(a.row-b.row)*(g.cardH+g.gapY))
}

func (g radarGrid) isReserved(cell radarCell) bool {
	return slices.Contains(g.homes, cell) || (cell.row == g.ownerRow && slices.Contains(g.ownerCols, cell.col))
}

func (g radarGrid) offset(cells []radarCell) float64 {
	var x, y float64
	for _, cell := range cells {
		x += (float64(cell.col) - float64(g.cols-1)/2) * (g.cardW + g.gapX)
		y += float64(cell.row-g.ownerRow) * (g.cardH + g.gapY)
	}
	return math.Hypot(x, y)
}

func compareRadarAgents(a, b RadarAgent) int {
	if order := a.FirstSeen.Compare(b.FirstSeen); order != 0 {
		return order
	}
	return strings.Compare(a.ID, b.ID)
}

func radarHash(id string) int {
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(id))
	return int(hash.Sum32() >> 1)
}

func radarIsSmall(leads []RadarLead) bool {
	limit := 2
	if len(leads) == 2 {
		limit = 1
	}
	return len(leads) > 0 && len(leads) <= 2 && !slices.ContainsFunc(leads, func(lead RadarLead) bool {
		return lead.Hidden > 0 || len(lead.Subagents) > limit
	})
}

func radarSmall(room radarRoom, leads []RadarLead) RadarLayout {
	layout := RadarLayout{Width: room.width, Height: room.height, OwnerX: room.width / 2, OwnerY: room.height / 2, Large: true}
	right, bottom := room.width-room.cardW, room.height-room.cardH
	columns := []float64{0, right}
	for index, lead := range leads {
		x := columns[index]
		if len(leads) == 1 {
			x = right / 2
		}
		layout.Cards = append(layout.Cards, RadarCard{ID: lead.ID, X: x, W: room.cardW, H: room.cardH})
		subagents := slices.Clone(lead.Subagents)
		slices.SortStableFunc(subagents, compareRadarAgents)
		for position, agent := range subagents {
			card := RadarCard{ID: agent.ID, LeadID: lead.ID, X: columns[index+position], Y: bottom, W: room.cardW, H: room.cardH}
			layout.Cards = append(layout.Cards, card)
		}
	}
	return layout
}

package domain

import (
	"fmt"
	"math"
	"testing"
	"time"
)

func radarTeam(leads, subagents int) []RadarLead {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	team := make([]RadarLead, leads)
	for index := range team {
		team[index].RadarAgent = RadarAgent{ID: fmt.Sprintf("lead-%d", index), FirstSeen: start.Add(time.Duration(index) * time.Second)}
	}
	for index := range subagents {
		lead := &team[index%leads]
		lead.Subagents = append(lead.Subagents, RadarAgent{ID: fmt.Sprintf("sub-%d", index), FirstSeen: start.Add(time.Duration(index+10) * time.Second)})
	}
	return team
}

func radarSpots(layout RadarLayout) map[string]RadarCard {
	spots := map[string]RadarCard{}
	for _, card := range layout.Cards {
		if card.More == 0 {
			spots[card.ID] = card
		}
	}
	return spots
}

func overlaps(a, b RadarCard) bool {
	return a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
}

func TestRadarCardsNeverOverlapAndAccountForEveryAgent(t *testing.T) {
	for _, shape := range []RadarShape{RadarWide, RadarNarrow} {
		for leads := 1; leads <= 4; leads++ {
			for subagents := 0; subagents <= 24; subagents++ {
				layout := LayoutRadar(shape, radarTeam(leads, subagents))
				counted := 0
				for index, card := range layout.Cards {
					counted += max(card.More, 1)
					if card.X < 0 || card.Y < 0 || card.X+card.W > layout.Width || card.Y+card.H > layout.Height {
						t.Fatalf("shape %d %d/%d: card %+v outside", shape, leads, subagents, card)
					}
					if math.Abs(card.X+card.W/2-layout.OwnerX) < card.W/2+RadarOwnerRadius && math.Abs(card.Y+card.H/2-layout.OwnerY) < card.H/2+RadarOwnerRadius {
						t.Fatalf("shape %d %d/%d: card %+v covers the owner", shape, leads, subagents, card)
					}
					for _, other := range layout.Cards[index+1:] {
						if overlaps(card, other) {
							t.Fatalf("shape %d %d/%d: %+v overlaps %+v", shape, leads, subagents, card, other)
						}
					}
				}
				if counted != leads+subagents {
					t.Fatalf("shape %d %d/%d: counted %d", shape, leads, subagents, counted)
				}
			}
		}
	}
}

func TestRadarGroupsOnlyAboveTwelveCards(t *testing.T) {
	for _, card := range LayoutRadar(RadarWide, radarTeam(3, 9)).Cards {
		if card.More > 0 {
			t.Fatalf("grouped at twelve: %+v", card)
		}
	}
	team := radarTeam(2, 14)
	team[0].Hidden = 3
	more := map[string]int{}
	for _, card := range LayoutRadar(RadarWide, team).Cards {
		if card.More > 0 {
			more[card.LeadID] = card.More
		}
	}
	if more["lead-0"] != 5 || more["lead-1"] != 2 {
		t.Fatalf("more = %v", more)
	}
}

func TestRadarPositionsStayWhileNewerAgentsComeAndGo(t *testing.T) {
	for _, shape := range []RadarShape{RadarWide, RadarNarrow} {
		before := radarSpots(LayoutRadar(shape, radarTeam(2, 5)))
		newLead := RadarLead{RadarAgent: RadarAgent{ID: "lead-new", FirstSeen: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)}}
		for _, team := range [][]RadarLead{radarTeam(2, 8), append(radarTeam(2, 5), newLead)} {
			after := radarSpots(LayoutRadar(shape, team))
			for id, card := range before {
				moved := after[id]
				if shape == RadarWide && (moved.X != card.X || moved.Y != card.Y) {
					t.Fatalf("%s moved from %+v to %+v", id, card, moved)
				}
				if moved.X != card.X {
					t.Fatalf("%s changed column", id)
				}
			}
		}
	}
}

func TestRadarPlacesSubagentBesideItsOwnLead(t *testing.T) {
	layout := LayoutRadar(RadarWide, radarTeam(4, 8))
	spots := radarSpots(layout)
	distance := func(a, b RadarCard) float64 { return math.Hypot(a.X-b.X, a.Y-b.Y) }
	for _, card := range layout.Cards {
		if card.LeadID == "" {
			continue
		}
		for lead := range 4 {
			other := spots[fmt.Sprintf("lead-%d", lead)]
			if distance(card, other) < distance(card, spots[card.LeadID]) {
				t.Fatalf("%s is nearer %s than its lead %s", card.ID, other.ID, card.LeadID)
			}
		}
	}
}

func TestRadarDrawsSmallTeamsWithLargeCardsAroundTheOwner(t *testing.T) {
	dense := LayoutRadar(RadarWide, radarTeam(2, 6)).Cards[0]
	for _, team := range [][]RadarLead{radarTeam(1, 0), radarTeam(1, 2), radarTeam(2, 2)} {
		layout := LayoutRadar(RadarWide, team)
		spots := radarSpots(layout)
		for _, card := range layout.Cards {
			if card.W <= dense.W || card.H <= dense.H {
				t.Fatalf("card is not large: %+v", card)
			}
			if card.LeadID == "" && card.Y >= layout.OwnerY {
				t.Fatalf("lead is not above the owner: %+v", card)
			}
			if card.LeadID == "" {
				continue
			}
			if card.Y <= layout.OwnerY {
				t.Fatalf("subagent is not below the owner: %+v", card)
			}
			if len(team) == 2 && card.X != spots[card.LeadID].X {
				t.Fatalf("subagent %s is not under its lead", card.ID)
			}
		}
	}
}

func radarOffset(layout RadarLayout) float64 {
	var x, y float64
	for _, card := range layout.Cards {
		x += card.X + card.W/2 - layout.OwnerX
		y += card.Y + card.H/2 - layout.OwnerY
	}
	return math.Hypot(x, y) / float64(len(layout.Cards))
}

func TestRadarSpreadsCardsAroundTheOwner(t *testing.T) {
	const allowed = 125.0
	for leads := 1; leads <= 4; leads++ {
		for subagents := 4; subagents <= 12; subagents++ {
			if offset := radarOffset(LayoutRadar(RadarWide, radarTeam(leads, subagents))); offset > allowed {
				t.Errorf("%d leads, %d subagents: cards sit %.0f from the owner on average, want at most %.0f", leads, subagents, offset, allowed)
			}
		}
	}
}

func TestRadarSmallTeamGetsLargeCardsAndDenseTeamGetsDense(t *testing.T) {
	const largeHeight, denseHeight = 104, 78
	for _, shape := range []RadarShape{RadarWide, RadarNarrow} {
		small := LayoutRadar(shape, radarTeam(1, 0))
		dense := LayoutRadar(shape, radarTeam(3, 4))

		if !small.Large || small.Cards[0].H != largeHeight {
			t.Errorf("shape %d small team: large=%v height=%v", shape, small.Large, small.Cards[0].H)
		}
		if dense.Large || dense.Cards[0].H != denseHeight {
			t.Errorf("shape %d dense team: large=%v height=%v", shape, dense.Large, dense.Cards[0].H)
		}
	}
}

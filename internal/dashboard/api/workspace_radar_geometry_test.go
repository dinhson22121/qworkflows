package api

import (
	"math"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

func TestRadarRectEdgeStopsAtTheBorderOfTheBox(t *testing.T) {
	half := radarPoint{X: 10, Y: 5}

	right := radarRectEdge(radarPoint{}, radarPoint{X: 100, Y: 50}, half)
	down := radarRectEdge(radarPoint{}, radarPoint{X: 0, Y: 100}, half)

	if right != (radarPoint{X: 10, Y: 5}) {
		t.Errorf("toward the corner = %+v, want the corner", right)
	}
	if down != (radarPoint{X: 0, Y: 5}) {
		t.Errorf("straight down = %+v, want the bottom middle", down)
	}
}

func TestRadarCircleEdgeStopsAtTheOwnerRadius(t *testing.T) {
	edge := radarCircleEdge(radarPoint{}, radarPoint{X: 3, Y: 4}, domain.RadarOwnerRadius)

	want := radarPoint{X: 3 * domain.RadarOwnerRadius / 5, Y: 4 * domain.RadarOwnerRadius / 5}
	if math.Abs(edge.X-want.X) > 1e-9 || math.Abs(edge.Y-want.Y) > 1e-9 {
		t.Errorf("edge = %+v, want %+v", edge, want)
	}
}

func TestRadarSpokesRunFromTheOwnerToTheOuterRing(t *testing.T) {
	layout := domain.RadarLayout{OwnerX: 200, OwnerY: 200}

	spokes := radarSpokes(layout)

	if len(spokes) != radarSpokeCount {
		t.Fatalf("spokes = %d, want %d", len(spokes), radarSpokeCount)
	}
	first := spokes[0]
	if first.X1 != formatCoord(200+domain.RadarOwnerRadius) || first.Y1 != formatCoord(200) {
		t.Errorf("first spoke starts at %s,%s", first.X1, first.Y1)
	}
	if first.X2 != formatCoord(200+radarRings[len(radarRings)-1]) {
		t.Errorf("first spoke ends at %s", first.X2)
	}
}

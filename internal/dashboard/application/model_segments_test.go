package application

import (
	"fmt"
	"slices"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

func TestModelSlotsFollowFirstUseNotRank(t *testing.T) {
	slots := ModelSlots(map[string]ModelHistory{
		"late-big":  {Tokens: 900, FirstDay: "2026-12-05"},
		"early-low": {Tokens: 10, FirstDay: "2026-11-01"},
		"middle":    {Tokens: 50, FirstDay: "2026-11-20"},
	})
	want := map[string]int{"early-low": 1, "middle": 2, "late-big": 3}
	if !equalSlots(slots, want) {
		t.Fatalf("slots = %v, want %v", slots, want)
	}
}

func TestModelSlotsKeepTheEightLargestWhenMoreThanEight(t *testing.T) {
	history := map[string]ModelHistory{}
	for i := range 9 {
		history[fmt.Sprintf("m%d", i)] = ModelHistory{Tokens: int64(100 + i), FirstDay: fmt.Sprintf("2026-11-%02d", i+1)}
	}
	slots := ModelSlots(history)
	if len(slots) != MaxModelSlots {
		t.Fatalf("kept %d models, want %d", len(slots), MaxModelSlots)
	}
	if _, kept := slots["m0"]; kept {
		t.Fatal("the smallest model must go to Other")
	}
	if slots["m8"] != 8 {
		t.Fatalf("m8 slot = %d, want 8 (first use order among the kept)", slots["m8"])
	}
}

func TestModelSlotsBreakTokenTiesByName(t *testing.T) {
	history := map[string]ModelHistory{}
	for i := range 9 {
		history[fmt.Sprintf("tie-%d", 8-i)] = ModelHistory{Tokens: 5, FirstDay: "2026-11-01"}
	}
	slots := ModelSlots(history)
	if _, kept := slots["tie-8"]; kept {
		t.Fatal("ties must be broken by name ascending, so tie-8 is the one that falls to Other")
	}
	if _, kept := slots["tie-0"]; !kept {
		t.Fatal("tie-0 must keep a slot")
	}
}

func TestStackSegmentsSumToThePointAndPutOtherLast(t *testing.T) {
	slots := map[string]int{"opus": 2, "sonnet": 1}
	segments := stackSegments(map[string]int64{"opus": 30, "sonnet": 20, "mystery": 7, "zero": 0}, slots)
	want := []ModelSegment{{Name: "sonnet", Slot: 1, Tokens: 20}, {Name: "opus", Slot: 2, Tokens: 30}, {Slot: OtherSlot, Tokens: 7}}
	if !slices.Equal(segments, want) {
		t.Fatalf("segments = %+v, want %+v", segments, want)
	}
}

func TestStackSegmentsWithNoTokensIsEmpty(t *testing.T) {
	if got := stackSegments(nil, map[string]int{"a": 1}); len(got) != 0 {
		t.Fatalf("segments = %+v, want none", got)
	}
}

func modelAgent(id string, rate agentsapp.UsageRate, days map[string]int64, hours map[int]int64) agentsapp.Summary {
	agent := agentsapp.Summary{ID: id, Kind: agentsapp.KindLead, Project: id, Status: agentsapp.StatusFinished,
		LastActivity: testNow.Add(-time.Hour), UsageByDay: map[string]map[agentsapp.UsageRate]agentsapp.TokenUsage{},
		UsageByHour: map[int]map[agentsapp.UsageRate]agentsapp.TokenUsage{}}
	for day, output := range days {
		agent.UsageByDay[day] = byRate(rate, output)
	}
	for hour, output := range hours {
		agent.UsageByHour[hour] = byRate(rate, output)
	}
	return agent
}

func segmentSlot(points []TrendPoint, name string) int {
	for _, point := range points {
		for _, seg := range point.Models {
			if seg.Name == name {
				return seg.Slot
			}
		}
	}
	return -1
}

func TestTrendSegmentsSumToPointAndModelListForEveryRange(t *testing.T) {
	agents := []agentsapp.Summary{
		modelAgent("a", opus, map[string]int64{testNow.Format("2006-01-02"): 400, testNow.AddDate(0, 0, -3).Format("2006-01-02"): 90}, map[int]int64{testNow.Hour(): 400}),
		modelAgent("b", sonnet, map[string]int64{testNow.AddDate(0, 0, -1).Format("2006-01-02"): 70}, map[int]int64{testNow.Hour() - 1: 30, testNow.Hour() + 2: 999}),
		modelAgent("c", unpriced, map[string]int64{testNow.Format("2006-01-02"): 5}, map[int]int64{testNow.Hour(): 5}),
	}
	for _, days := range []int{todayRange, 7, 30} {
		ov := overviewAt(days, agents, nil)
		assertSegmentsMatch(t, ov)
	}
}

func assertSegmentsMatch(t *testing.T, ov Overview) {
	t.Helper()
	perModel := map[string]int64{}
	var other int64
	for _, point := range ov.Trend {
		var sum int64
		for _, seg := range point.Models {
			sum += seg.Tokens
			if seg.Slot == OtherSlot {
				other += seg.Tokens
				continue
			}
			perModel[seg.Name] += seg.Tokens
		}
		if sum != point.Tokens {
			t.Fatalf("days=%d point %s: segments sum %d, tokens %d", ov.Days, point.At, sum, point.Tokens)
		}
	}
	var wantOther int64
	for _, model := range ov.Models {
		if _, named := perModel[model.Name]; !named {
			wantOther += model.Tokens
			continue
		}
		if perModel[model.Name] != model.Tokens {
			t.Fatalf("days=%d model %q: chart %d, list %d", ov.Days, model.Name, perModel[model.Name], model.Tokens)
		}
	}
	if other != wantOther {
		t.Fatalf("days=%d Other: chart %d, list %d", ov.Days, other, wantOther)
	}
}

func TestModelColourIsTheSameInEveryRange(t *testing.T) {
	agents := []agentsapp.Summary{
		modelAgent("a", opus, map[string]int64{testNow.Format("2006-01-02"): 400, testNow.AddDate(0, 0, -5).Format("2006-01-02"): 10}, map[int]int64{testNow.Hour(): 400}),
		modelAgent("b", sonnet, map[string]int64{testNow.AddDate(0, 0, -2).Format("2006-01-02"): 70}, nil),
	}
	today := overviewAt(todayRange, agents, nil).Trend
	week := overviewAt(7, agents, nil).Trend
	month := overviewAt(30, agents, nil).Trend
	for _, name := range []string{agentsapp.ModelDisplayName(opus.Model), agentsapp.ModelDisplayName(sonnet.Model)} {
		slot := segmentSlot(week, name)
		if slot < 1 {
			t.Fatalf("%s has no slot in 7 days", name)
		}
		if got := segmentSlot(month, name); got != slot {
			t.Fatalf("%s slot in 30 days = %d, want %d", name, got, slot)
		}
		if got := segmentSlot(today, name); got != slot && got != -1 {
			t.Fatalf("%s slot in today = %d, want %d", name, got, slot)
		}
	}
}

func TestHourlyTrendCountsOnlyHoursUpToNow(t *testing.T) {
	agents := []agentsapp.Summary{modelAgent("a", opus, nil, map[int]int64{testNow.Hour(): 40, testNow.Hour() + 1: 999})}
	points := overviewAt(todayRange, agents, nil).Trend
	if len(points) != testNow.Hour()+1 {
		t.Fatalf("points = %d, want %d", len(points), testNow.Hour()+1)
	}
	if last := points[len(points)-1]; last.Tokens != 40 || len(last.Models) != 1 || last.Models[0].Tokens != 40 {
		t.Fatalf("current hour = %+v, want 40 tokens in one model", last)
	}
}

func TestUnknownModelGoesToOtherWhenOutsideEightSlots(t *testing.T) {
	var agents []agentsapp.Summary
	for i := range 9 {
		rate := agentsapp.UsageRate{Model: fmt.Sprintf("model-%d", i)}
		agents = append(agents, modelAgent(fmt.Sprintf("x%d", i), rate, map[string]int64{testNow.Format("2006-01-02"): int64(10 * (i + 1))}, nil))
	}
	points := overviewAt(7, agents, nil).Trend
	today := points[len(points)-1]
	last := today.Models[len(today.Models)-1]
	if last.Slot != OtherSlot || last.Tokens != 10 {
		t.Fatalf("last segment = %+v, want Other with the 10 tokens of the smallest model", last)
	}
	assertSegmentsMatch(t, overviewAt(7, agents, nil))
}

func equalSlots(got, want map[string]int) bool {
	if len(got) != len(want) {
		return false
	}
	for name, slot := range want {
		if got[name] != slot {
			return false
		}
	}
	return true
}

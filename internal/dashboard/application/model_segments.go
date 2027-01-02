package application

import (
	"cmp"
	"maps"
	"slices"
	"strings"
)

const MaxModelSlots = 8

const OtherSlot = 0

type ModelHistory struct {
	Tokens   int64
	FirstDay string
}

type ModelSegment struct {
	Name   string
	Slot   int
	Tokens int64
}

func ModelSlots(history map[string]ModelHistory) map[string]int {
	kept := slices.Collect(maps.Keys(history))
	slices.SortFunc(kept, func(a, b string) int {
		return cmp.Or(cmp.Compare(history[b].Tokens, history[a].Tokens), strings.Compare(a, b))
	})
	kept = kept[:min(len(kept), MaxModelSlots)]
	slices.SortFunc(kept, func(a, b string) int {
		return cmp.Or(strings.Compare(history[a].FirstDay, history[b].FirstDay), strings.Compare(a, b))
	})
	slots := make(map[string]int, len(kept))
	for i, name := range kept {
		slots[name] = i + 1
	}
	return slots
}

func stackSegments(byName map[string]int64, slots map[string]int) []ModelSegment {
	var segments []ModelSegment
	var other int64
	for name, tokens := range byName {
		if tokens <= 0 {
			continue
		}
		slot, known := slots[name]
		if !known {
			other += tokens
			continue
		}
		segments = append(segments, ModelSegment{Name: name, Slot: slot, Tokens: tokens})
	}
	slices.SortFunc(segments, func(a, b ModelSegment) int { return a.Slot - b.Slot })
	if other > 0 {
		segments = append(segments, ModelSegment{Slot: OtherSlot, Tokens: other})
	}
	return segments
}

func addModelTokens(byName map[string]int64, name string, tokens int64) map[string]int64 {
	if byName == nil {
		byName = map[string]int64{}
	}
	byName[name] += tokens
	return byName
}

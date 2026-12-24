package domain

import (
	"math"
	"slices"
)

const percentScale = 100

func Percent(part, total int64) int {
	if total <= 0 {
		return 0
	}
	return int(math.Round(float64(part) * percentScale / float64(total)))
}

type remainderSlot struct {
	index int
	value int64
	frac  float64
}

func LargestRemainderPercents(parts []int64) []int {
	out := make([]int, len(parts))
	var total int64
	for _, p := range parts {
		if p > 0 {
			total += p
		}
	}
	if total <= 0 {
		return out
	}
	slots := make([]remainderSlot, len(parts))
	sum := 0
	for i, p := range parts {
		if p <= 0 {
			slots[i] = remainderSlot{index: i}
			continue
		}
		exact := float64(p) * percentScale / float64(total)
		base := int(math.Floor(exact))
		out[i] = base
		sum += base
		slots[i] = remainderSlot{index: i, value: p, frac: exact - float64(base)}
	}
	slices.SortStableFunc(slots, func(a, b remainderSlot) int {
		if a.frac > b.frac {
			return -1
		}
		if a.frac < b.frac {
			return 1
		}
		if a.value != b.value {
			if a.value > b.value {
				return -1
			}
			return 1
		}
		return a.index - b.index
	})
	remaining := percentScale - sum
	for i := 0; i < remaining && i < len(slots); i++ {
		if slots[i].value > 0 {
			out[slots[i].index]++
		}
	}
	return out
}

package domain

import "math"

const percentScale = 100

func Percent(part, total int64) int {
	if total <= 0 {
		return 0
	}
	return int(math.Round(float64(part) * percentScale / float64(total)))
}

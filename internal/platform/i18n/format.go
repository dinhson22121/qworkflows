package i18n

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

const (
	secondsPerMinute = 60
	minutesPerHour   = 60
	groupSize        = 3
	compactThreshold = 1000
	compactRoundBase = 10
)

var compactUnits = []string{"K", "M", "B", "T"}

func (b *Bundle) Number(lang Lang, n int64) string {
	sep := ","
	if lang == VI {
		sep = "."
	}
	digits := strconv.FormatInt(n, 10)
	sign := ""
	if n < 0 {
		sign, digits = "-", digits[1:]
	}
	var groups []string
	for len(digits) > groupSize {
		groups = append([]string{digits[len(digits)-groupSize:]}, groups...)
		digits = digits[:len(digits)-groupSize]
	}
	groups = append([]string{digits}, groups...)
	return sign + strings.Join(groups, sep)
}

func (b *Bundle) Compact(lang Lang, n int64) string {
	sign := ""
	abs := float64(n)
	if n < 0 {
		sign = "-"
		abs = -abs
	}
	if abs < compactThreshold {
		return sign + strconv.FormatInt(int64(abs), 10)
	}
	unitIdx := -1
	scaled := abs
	for unitIdx+1 < len(compactUnits) && scaled >= compactThreshold {
		scaled /= compactThreshold
		unitIdx++
	}
	rounded := math.Round(scaled*compactRoundBase) / compactRoundBase
	if rounded >= compactThreshold && unitIdx+1 < len(compactUnits) {
		rounded = math.Round((rounded/compactThreshold)*compactRoundBase) / compactRoundBase
		unitIdx++
	}
	formatted := strconv.FormatFloat(rounded, 'f', 1, 64)
	if lang == VI {
		formatted = strings.Replace(formatted, ".", ",", 1)
	}
	return sign + formatted + compactUnits[unitIdx]
}

func (b *Bundle) Count(lang Lang, n int, oneKey, otherKey string) string {
	if n == 1 {
		return b.T(lang, oneKey, n)
	}
	return b.T(lang, otherKey, n)
}

func (b *Bundle) Money(lang Lang, usd float64) string {
	return fmt.Sprintf("$%.2f", usd)
}

func (b *Bundle) Duration(lang Lang, d time.Duration) string {
	total := int(d.Seconds())
	if total < 0 {
		total = 0
	}
	hours := total / (secondsPerMinute * minutesPerHour)
	minutes := total / secondsPerMinute % minutesPerHour
	seconds := total % secondsPerMinute
	switch {
	case hours > 0:
		return b.T(lang, "duration.hours_minutes", hours, minutes)
	case minutes > 0:
		return b.T(lang, "duration.minutes", minutes)
	default:
		return b.T(lang, "duration.seconds", seconds)
	}
}

func (b *Bundle) Clock(lang Lang, t time.Time) string {
	return t.Local().Format("15:04")
}

func (b *Bundle) Date(lang Lang, t time.Time) string {
	if lang == VI {
		return t.Local().Format("02/01/2006")
	}
	return t.Local().Format("01/02/2006")
}

func (b *Bundle) DateTime(lang Lang, t time.Time) string {
	return b.Date(lang, t) + " " + b.Clock(lang, t)
}

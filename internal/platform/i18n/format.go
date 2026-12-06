package i18n

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	secondsPerMinute = 60
	minutesPerHour   = 60
	groupSize        = 3
)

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

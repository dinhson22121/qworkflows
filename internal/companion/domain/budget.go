package domain

import "time"

const (
	DefaultDailyTokens int64 = 200000
	localDayLayout           = "2006-01-02"
)

type Budget struct {
	DailyTokens int64
}

func NewBudget(dailyTokens int64) Budget {
	if dailyTokens <= 0 {
		dailyTokens = DefaultDailyTokens
	}
	return Budget{DailyTokens: dailyTokens}
}

type DayLedger struct {
	day  string
	used int64
}

func (l *DayLedger) resetIfNewDay(now time.Time) {
	today := now.Local().Format(localDayLayout)
	if l.day != today {
		l.day = today
		l.used = 0
	}
}

func (l *DayLedger) Used(now time.Time) int64 {
	l.resetIfNewDay(now)
	return l.used
}

func (l *DayLedger) Remaining(budget Budget, now time.Time) int64 {
	l.resetIfNewDay(now)
	rem := budget.DailyTokens - l.used
	if rem < 0 {
		return 0
	}
	return rem
}

func (l *DayLedger) Exhausted(budget Budget, now time.Time) bool {
	return l.Remaining(budget, now) == 0
}

func (l *DayLedger) Consume(tokens int64, now time.Time) {
	l.resetIfNewDay(now)
	if tokens > 0 {
		l.used += tokens
	}
}

type LedgerState struct {
	Day  string
	Used int64
}

func RestoreLedger(state LedgerState) DayLedger {
	return DayLedger{day: state.Day, used: max(state.Used, 0)}
}

func (l *DayLedger) State() LedgerState {
	return LedgerState{Day: l.day, Used: l.used}
}

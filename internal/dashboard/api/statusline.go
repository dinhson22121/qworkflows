package api

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"

	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

const (
	maxStatusLineBytes  = 1 << 20
	statusLineFallback  = "Claude"
	statusLineSeparator = " · "
	maxUsedPercent      = 100
	maxResetSeconds     = 253402300799
)

type LimitsRecorder interface {
	Execute(reported domain.UsageLimits) error
}

type statusLineInput struct {
	Model struct {
		DisplayName string `json:"display_name"`
	} `json:"model"`
	RateLimits struct {
		FiveHour *statusLineWindow `json:"five_hour"`
		SevenDay *statusLineWindow `json:"seven_day"`
	} `json:"rate_limits"`
}

type statusLineWindow struct {
	UsedPercentage *float64 `json:"used_percentage"`
	ResetsAt       *float64 `json:"resets_at"`
}

// RunStatusLine prints the line before it saves, so a full disk does not hide the status.
func RunStatusLine(in io.Reader, out io.Writer, recorder LimitsRecorder) error {
	var input statusLineInput
	if err := json.NewDecoder(io.LimitReader(in, maxStatusLineBytes)).Decode(&input); err != nil {
		return fmt.Errorf("read status line input: %w", err)
	}
	limits := domain.UsageLimits{
		FiveHour: input.RateLimits.FiveHour.toDomain(),
		SevenDay: input.RateLimits.SevenDay.toDomain(),
	}
	if _, err := fmt.Fprintln(out, statusLine(input.Model.DisplayName, limits)); err != nil {
		return fmt.Errorf("print status line: %w", err)
	}
	return recorder.Execute(limits)
}

func (w *statusLineWindow) toDomain() *domain.LimitWindow {
	if w == nil || w.UsedPercentage == nil || w.ResetsAt == nil {
		return nil
	}
	if *w.UsedPercentage < 0 || *w.UsedPercentage > maxUsedPercent || *w.ResetsAt <= 0 || *w.ResetsAt > maxResetSeconds {
		return nil
	}
	return &domain.LimitWindow{UsedPercent: *w.UsedPercentage, ResetsAt: time.Unix(int64(*w.ResetsAt), 0).UTC()}
}

func statusLine(model string, limits domain.UsageLimits) string {
	name := strings.TrimSpace(strings.Map(printable, model))
	if name == "" {
		name = statusLineFallback
	}
	parts := []string{name}
	if limits.FiveHour != nil {
		parts = append(parts, fmt.Sprintf("5h %.0f%%", limits.FiveHour.UsedPercent))
	}
	if limits.SevenDay != nil {
		parts = append(parts, fmt.Sprintf("7d %.0f%%", limits.SevenDay.UsedPercent))
	}
	return strings.Join(parts, statusLineSeparator)
}

func printable(r rune) rune {
	if unicode.IsPrint(r) {
		return r
	}
	return -1
}

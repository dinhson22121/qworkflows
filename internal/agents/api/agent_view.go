package api

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/agents/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

const (
	keyAgentTokens        = "agent.tokens"
	keyStatusRunning      = "status.running"
	keyStatusFinished     = "status.finished"
	keyAgentStatusRunning = "agent.status.running"
	keyAgentStatusDone    = "agent.status.finished"
	keyTeamPrefix         = "team."
	separatorVI           = "."
	separatorDefault      = ","
	columnSeparator       = " · "
	thousandsGroupSize    = 3
	avatarFallback        = "?"
)

func agentStatusKey(status string) string {
	if status == string(domain.StatusRunning) {
		return keyAgentStatusRunning
	}
	return keyAgentStatusDone
}

func teamLabel(translate func(string, ...any) string, team string) string {
	key := keyTeamPrefix + team
	label := translate(key)
	if label == key {
		return team
	}
	return label
}

func headingType(s application.Summary) string {
	if s.AgentType != "" {
		return s.AgentType
	}
	return domain.TeamLead
}

func joinNonEmpty(values ...string) string {
	kept := make([]string, 0, len(values))
	for _, v := range values {
		if v != "" {
			kept = append(kept, v)
		}
	}
	return strings.Join(kept, columnSeparator)
}

func avatarLetter(family string) string {
	first, size := utf8.DecodeRuneInString(family)
	if size == 0 {
		return avatarFallback
	}
	return string(unicode.ToUpper(first))
}

func capitalize(s string) string {
	runes := []rune(s)
	if len(runes) == 0 {
		return s
	}
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

func thousandsSeparator(lang i18n.Lang) string {
	if lang == i18n.VI {
		return separatorVI
	}
	return separatorDefault
}

func groupThousands(n int64, separator string) string {
	digits := strconv.FormatInt(n, 10)
	sign := ""
	if n < 0 {
		sign = "-"
		digits = digits[1:]
	}
	var b strings.Builder
	b.WriteString(sign)
	for i, c := range digits {
		if i > 0 && (len(digits)-i)%thousandsGroupSize == 0 {
			b.WriteString(separator)
		}
		b.WriteRune(c)
	}
	return b.String()
}

func formatDuration(d time.Duration) string {
	d = d.Round(time.Second)
	hours := d / time.Hour
	minutes := d % time.Hour / time.Minute
	seconds := d % time.Minute / time.Second
	switch {
	case hours > 0:
		return fmt.Sprintf("%dh %dm", hours, minutes)
	case minutes > 0:
		return fmt.Sprintf("%dm %ds", minutes, seconds)
	default:
		return fmt.Sprintf("%ds", seconds)
	}
}

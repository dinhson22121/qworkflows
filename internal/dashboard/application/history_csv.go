package application

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

var historyCSVHeader = []string{
	"id",
	"group",
	"task",
	"project",
	"ticket",
	"branch",
	"agent_type",
	"model",
	"source",
	"status",
	"last_activity",
	"duration_seconds",
	"input_tokens",
	"output_tokens",
	"cache_read_tokens",
	"cache_creation_tokens",
	"total_tokens",
	"cost_usd",
	"priced",
}

func SanitizeCSVCell(value string) string {
	trimmed := strings.TrimLeftFunc(value, isIgnoredCSVLead)
	if trimmed == "" {
		return value
	}
	switch trimmed[0] {
	case '=', '+', '-', '@':
		return "'" + value
	}
	return value
}

func isIgnoredCSVLead(r rune) bool {
	return unicode.IsSpace(r) || unicode.IsControl(r) || r == '\uFEFF'
}

const utf8BOM = "\xEF\xBB\xBF"

func (b BuildHistory) ExportCSV(w io.Writer, raw HistoryFilter, now time.Time) error {
	all := onDay(b.Agents.Execute(now), domain.ValidDay(raw.Day))
	buckets := groupHistoryAgents(all)
	filter := normalizeHistoryFilter(raw, collectHistoryOptions(all, buckets))
	filtering := hasActiveHistoryFilter(filter)
	groups := b.buildFilteredGroups(buckets, filter)

	if _, err := io.WriteString(w, utf8BOM); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	if err := cw.Write(historyCSVHeader); err != nil {
		return err
	}
	for _, g := range groups {
		for _, a := range g.Agents {
			if filtering && !a.Matched {
				continue
			}
			if err := cw.Write(historyCSVRecord(g, a)); err != nil {
				return err
			}
		}
	}
	cw.Flush()
	return cw.Error()
}

func historyCSVRecord(g HistoryGroup, a HistoryAgent) []string {
	lastAct := ""
	if !a.LastActivity.IsZero() {
		lastAct = a.LastActivity.Format(time.RFC3339)
	}
	cells := []string{
		a.ID,
		g.ID,
		a.Task,
		a.Project,
		a.Ticket,
		a.Branch,
		a.Type,
		a.Model,
		a.Source,
		a.Status,
		lastAct,
		strconv.FormatInt(int64(a.Duration/time.Second), 10),
		strconv.FormatInt(a.Tokens.Input, 10),
		strconv.FormatInt(a.Tokens.Output, 10),
		strconv.FormatInt(a.Tokens.CacheRead, 10),
		strconv.FormatInt(a.Tokens.CacheCreation, 10),
		strconv.FormatInt(a.Tokens.Total, 10),
		fmt.Sprintf("%.4f", a.Cost),
		strconv.FormatBool(!a.Unpriced),
	}
	for i, cell := range cells {
		cells[i] = SanitizeCSVCell(cell)
	}
	return cells
}

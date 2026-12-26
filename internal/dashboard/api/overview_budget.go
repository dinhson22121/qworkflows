package api

import (
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	maxBudgetForm  = 4 << 10
	outcomeSaved   = "saved"
	outcomeInvalid = "invalid"
	outcomeFailed  = "failed"
)

type budgetNote struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Body  string `json:"body"`
}

func (h handler) saveBudget(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBudgetForm)
	outcome := h.storeBudget(r)
	target := url.Values{queryBudget: {outcome}}
	if param := r.PostFormValue(queryRange); param != rangeToday && overviewRanges[param] != 0 {
		target.Set(queryRange, param)
	}
	http.Redirect(w, r, "/?"+target.Encode(), http.StatusSeeOther)
}

func (h handler) storeBudget(r *http.Request) string {
	if err := r.ParseForm(); err != nil {
		return outcomeInvalid
	}
	usd, usdOK := parseAmount(r.PostForm.Get("usd"), domain.MaxDailyUSD)
	millions, tokensOK := parseAmount(r.PostForm.Get("tokens_millions"), float64(domain.MaxDailyTokens)/tokensPerMillion)
	if !usdOK || !tokensOK {
		return outcomeInvalid
	}
	tokens := int64(math.Round(millions * tokensPerMillion))
	if millions > 0 && tokens == 0 {
		return outcomeInvalid
	}
	err := h.deps.Budget.Execute(usd, tokens)
	switch {
	case errors.Is(err, domain.ErrInvalidBudget):
		return outcomeInvalid
	case err != nil:
		log.Printf("dashboard: %v", err)
		return outcomeFailed
	}
	return outcomeSaved
}

func parseAmount(raw string, biggest float64) (float64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, true
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(value) || value < 0 || value > biggest {
		return 0, false
	}
	return value, true
}

func (h handler) budgetNotes(w http.ResponseWriter, r *http.Request) {
	page := web.NewPage(h.deps.Bundle, r, overviewTitleKey, overviewBodyClass)
	notes := budgetNotesFor(page, h.deps.Check.Execute(h.deps.Now()))
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(map[string][]budgetNote{"notes": notes}); err != nil {
		log.Printf("dashboard: write budget notes: %v", err)
	}
}

func budgetNotesFor(page web.Page, status application.BudgetStatus) []budgetNote {
	var used []string
	if status.DailyUSD > 0 {
		used = append(used, page.T("overview.v4.note.of", page.Money(status.Spent), page.Money(status.DailyUSD)))
	}
	if status.DailyTokens > 0 {
		of := page.T("overview.v4.note.of", page.Compact(status.Tokens), page.Compact(status.DailyTokens))
		used = append(used, page.T("overview.agent.tokens", of))
	}
	notes := []budgetNote{}
	for _, threshold := range levelThresholds[status.Level] {
		notes = append(notes, budgetNote{
			Key:   status.Day + ":" + strconv.Itoa(threshold),
			Title: page.T("overview.v4.note.title", threshold),
			Body:  page.T("overview.v4.note.body", strings.Join(used, dotSeparator)),
		})
	}
	return notes
}

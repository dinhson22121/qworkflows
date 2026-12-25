package domain

import (
	"maps"
	"regexp"
	"strings"
)

var modelSuffixes = regexp.MustCompile(`(?:-(?:low|medium|high|xhigh|max|\d{8})|\[[^\[\]]*\])+$`)

type PriceList map[string]ModelPrice

// Source: https://platform.claude.com/docs/en/about-claude/pricing (2026-12-22).
var apiListPrices = PriceList{
	"claude-fable-5-2":  {Standard: Price{Input: 8, Output: 40, CacheRead: 0.2}},
	"claude-mythos-5-2": {Standard: Price{Input: 8, Output: 40, CacheRead: 0.2}},
	"claude-fable-5-1":  {Standard: Price{Input: 10, Output: 50, CacheRead: 0.25}},
	"claude-mythos-5-1": {Standard: Price{Input: 10, Output: 50, CacheRead: 0.25}},
	"claude-fable-5":    {Standard: Price{Input: 10, Output: 50, CacheRead: 1}},
	"claude-mythos-5":   {Standard: Price{Input: 10, Output: 50, CacheRead: 1}},
	"claude-opus-5-6":   {Standard: Price{Input: 4, Output: 20, CacheRead: 0.2}},
	"claude-opus-5-5":   {Standard: Price{Input: 4, Output: 20, CacheRead: 0.2}},
	"claude-opus-5":     {Standard: Price{Input: 5, Output: 25, CacheRead: 0.5}},
	"claude-opus-4-8":   {Standard: Price{Input: 5, Output: 25, CacheRead: 0.5}},
	"claude-opus-4-7":   {Standard: Price{Input: 5, Output: 25, CacheRead: 0.5}},
	"claude-opus-4-6":   {Standard: Price{Input: 5, Output: 25, CacheRead: 0.5}},
	"claude-opus-4-5":   {Standard: Price{Input: 5, Output: 25, CacheRead: 0.5}},
	"claude-opus-4-1":   {Standard: Price{Input: 15, Output: 75, CacheRead: 1.5}},
	"claude-opus-4":     {Standard: Price{Input: 15, Output: 75, CacheRead: 1.5}},
	"claude-sonnet-5-6": {Standard: Price{Input: 2, Output: 10, CacheRead: 0.1}},
	"claude-sonnet-5-5": {Standard: Price{Input: 2, Output: 10, CacheRead: 0.1}},
	"claude-sonnet-5":   {Standard: Price{Input: 2, Output: 10, CacheRead: 0.2}},
	"claude-sonnet-4-6": {Standard: Price{Input: 3, Output: 15, CacheRead: 0.3}},
	"claude-sonnet-4-5": {Standard: Price{Input: 3, Output: 15, CacheRead: 0.3}},
	"claude-sonnet-4":   {Standard: Price{Input: 3, Output: 15, CacheRead: 0.3}},
	"claude-haiku-5-5": {
		Standard:   Price{Input: 0.1, Output: 0.5, CacheRead: 0.01},
		LongPrompt: &Price{Input: 0.5, Output: 2.5, CacheRead: 0.05},
	},
	"claude-haiku-4-5": {Standard: Price{Input: 1, Output: 5, CacheRead: 0.1}},
}

func APIListPrices() PriceList {
	return maps.Clone(apiListPrices)
}

func (l PriceList) With(overrides map[string]Price) PriceList {
	merged := make(PriceList, len(l)+len(overrides))
	maps.Copy(merged, l)
	for model, price := range overrides {
		merged[strings.ToLower(model)] = ModelPrice{Standard: price}
	}
	return merged
}

func (l PriceList) Find(model string) ModelPrice {
	price, _ := l.lookup(model)
	return price
}

func (l PriceList) Has(model string) bool {
	_, ok := l.lookup(model)
	return ok
}

func (l PriceList) lookup(model string) (ModelPrice, bool) {
	exact := strings.ToLower(model)
	if price, ok := l[exact]; ok {
		return price, true
	}
	price, ok := l[modelSuffixes.ReplaceAllString(exact, "")]
	return price, ok
}

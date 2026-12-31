package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

//go:embed locales/*.json
var localeFiles embed.FS

type Lang string

const (
	VI Lang = "vi"
	EN Lang = "en"

	CookieName  = "qw_lang"
	DefaultLang = EN
)

var supported = []Lang{VI, EN}

type Bundle struct {
	messages map[Lang]map[string]string
}

func Load() (*Bundle, error) {
	b := &Bundle{messages: map[Lang]map[string]string{}}
	for _, lang := range supported {
		raw, err := localeFiles.ReadFile("locales/" + string(lang) + ".json")
		if err != nil {
			return nil, err
		}
		m := map[string]string{}
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, fmt.Errorf("parse %s locale: %w", lang, err)
		}
		b.messages[lang] = m
	}
	return b, nil
}

func (b *Bundle) Keys(lang Lang) []string {
	keys := make([]string, 0, len(b.messages[lang]))
	for k := range b.messages[lang] {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func (b *Bundle) T(lang Lang, key string, args ...any) string {
	msg, ok := b.messages[lang][key]
	if !ok {
		msg, ok = b.messages[DefaultLang][key]
	}
	if !ok {
		return key
	}
	if len(args) == 0 {
		return msg
	}
	return fmt.Sprintf(msg, args...)
}

func Parse(code string) (Lang, bool) {
	for _, l := range supported {
		if strings.EqualFold(strings.TrimSpace(code), string(l)) {
			return l, true
		}
	}
	return "", false
}

func FromRequest(r *http.Request) Lang {
	if c, err := r.Cookie(CookieName); err == nil {
		if l, ok := Parse(c.Value); ok {
			return l
		}
	}
	return fromAcceptLanguage(r.Header.Get("Accept-Language"))
}

func fromAcceptLanguage(header string) Lang {
	bestLang := DefaultLang
	bestQ := 0.0
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		tag, params, hasParams := strings.Cut(part, ";")
		q := 1.0
		if hasParams {
			var ok bool
			q, ok = parseQuality(params)
			if !ok {
				continue
			}
		}
		if q <= 0 {
			continue
		}
		primary, _, _ := strings.Cut(strings.TrimSpace(tag), "-")
		if l, ok := Parse(primary); ok && q > bestQ {
			bestLang = l
			bestQ = q
		}
	}
	return bestLang
}

func parseQuality(params string) (float64, bool) {
	q := 1.0
	seen := false
	for _, item := range strings.Split(params, ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(item), "=")
		if !ok || !strings.EqualFold(strings.TrimSpace(k), "q") {
			continue
		}
		if seen {
			return 0, false
		}
		seen = true
		parsed, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed < 0 || parsed > 1 {
			return 0, false
		}
		q = parsed
	}
	return q, true
}

package web

import (
	"net/http"
	"strings"
	"time"

	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

type NavOption struct {
	Code   string
	Href   string
	Label  string
	Active bool
}

type Page struct {
	Lang         string
	Theme        string
	ActiveNav    string
	NavLanguages []NavOption
	NavThemes    []NavOption
	Title        string
	BodyClass    string
	Scripts      []string
	T            func(key string, args ...any) string
	Num          func(n int64) string
	Compact      func(n int64) string
	Count        func(n int, oneKey, otherKey string) string
	Money        func(usd float64) string
	Dur          func(d time.Duration) string
	Clock        func(t time.Time) string
	Date         func(t time.Time) string
	DateTime     func(t time.Time) string
}

var navLangs = []i18n.Lang{i18n.VI, i18n.EN}

func NewPage(bundle *i18n.Bundle, r *http.Request, titleKey, bodyClass string, scripts ...string) Page {
	lang := i18n.FromRequest(r)
	theme := ThemeFromRequest(r)
	translate := func(key string, args ...any) string { return bundle.T(lang, key, args...) }
	langs := make([]NavOption, 0, len(navLangs))
	for _, code := range navLangs {
		langs = append(langs, NavOption{
			Code:   string(code),
			Href:   "/auth/lang/" + string(code),
			Label:  strings.ToUpper(string(code)),
			Active: code == lang,
		})
	}
	themes := make([]NavOption, 0, len(supportedThemes))
	for _, mode := range supportedThemes {
		themes = append(themes, NavOption{
			Code:   string(mode),
			Href:   "/auth/theme/" + string(mode),
			Label:  translate("theme." + string(mode)),
			Active: mode == theme,
		})
	}
	return Page{
		Lang:         string(lang),
		Theme:        string(theme),
		NavLanguages: langs,
		NavThemes:    themes,
		Title:        translate(titleKey),
		BodyClass:    bodyClass,
		Scripts:      scripts,
		T:            translate,
		Num:          func(n int64) string { return bundle.Number(lang, n) },
		Compact:      func(n int64) string { return bundle.Compact(lang, n) },
		Count:        func(n int, oneKey, otherKey string) string { return bundle.Count(lang, n, oneKey, otherKey) },
		Money:        func(usd float64) string { return bundle.Money(lang, usd) },
		Dur:          func(d time.Duration) string { return bundle.Duration(lang, d) },
		Clock:        func(t time.Time) string { return bundle.Clock(lang, t) },
		Date:         func(t time.Time) string { return bundle.Date(lang, t) },
		DateTime:     func(t time.Time) string { return bundle.DateTime(lang, t) },
	}
}

func (p Page) WithNav(active string) Page {
	p.ActiveNav = active
	scripts := append([]string(nil), p.Scripts...)
	hasStream := false
	hasAlerts := false
	for _, script := range scripts {
		if script == "stream.js" {
			hasStream = true
		}
		if script == "alerts.js" {
			hasAlerts = true
		}
	}
	if !hasStream {
		scripts = append([]string{"stream.js"}, scripts...)
	}
	if !hasAlerts {
		scripts = append(scripts, "alerts.js")
	}
	p.Scripts = scripts
	return p
}

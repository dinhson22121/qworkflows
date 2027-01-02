package web

import (
	"net/http"
	"slices"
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
	NavDevices   bool
	NavLanguages []NavOption
	NavThemes    []NavOption
	Title        string
	BodyClass    string
	Version      BuildVersion
	Account      AccountView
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
		NavDevices:   DevicesNavFrom(r.Context()),
		NavLanguages: langs,
		NavThemes:    themes,
		Title:        translate(titleKey),
		BodyClass:    bodyClass,
		Version:      buildVersion,
		Account:      accountView(r),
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

func accountView(r *http.Request) AccountView {
	if r == nil {
		return AccountView{}
	}
	account, ok := accountFrom(r.Context())
	if !ok {
		return AccountView{}
	}
	return NewAccountView(account)
}

const (
	sessionScript = "session.js"
	streamScript  = "stream.js"
	alertsScript  = "alerts.js"
	readingScript = "reading.js"
)

func (p Page) WithNav(active string) Page {
	p.ActiveNav = active
	scripts := slices.DeleteFunc(slices.Clone(p.Scripts), func(script string) bool { return script == sessionScript })
	if !slices.Contains(scripts, streamScript) {
		scripts = append([]string{streamScript}, scripts...)
	}
	scripts = append([]string{sessionScript}, scripts...)
	if !slices.Contains(scripts, alertsScript) {
		scripts = append(scripts, alertsScript)
	}
	if !slices.Contains(scripts, readingScript) {
		scripts = append(scripts, readingScript)
	}
	p.Scripts = scripts
	return p
}

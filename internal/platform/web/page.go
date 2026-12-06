package web

import (
	"net/http"
	"time"

	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

type Page struct {
	Lang      string
	Title     string
	BodyClass string
	Scripts   []string
	T         func(key string, args ...any) string
	Num       func(n int64) string
	Money     func(usd float64) string
	Dur       func(d time.Duration) string
	Clock     func(t time.Time) string
	Date      func(t time.Time) string
	DateTime  func(t time.Time) string
}

func NewPage(bundle *i18n.Bundle, r *http.Request, titleKey, bodyClass string, scripts ...string) Page {
	lang := i18n.FromRequest(r)
	translate := func(key string, args ...any) string { return bundle.T(lang, key, args...) }
	return Page{
		Lang:      string(lang),
		Title:     translate(titleKey),
		BodyClass: bodyClass,
		Scripts:   scripts,
		T:         translate,
		Num:       func(n int64) string { return bundle.Number(lang, n) },
		Money:     func(usd float64) string { return bundle.Money(lang, usd) },
		Dur:       func(d time.Duration) string { return bundle.Duration(lang, d) },
		Clock:     func(t time.Time) string { return bundle.Clock(lang, t) },
		Date:      func(t time.Time) string { return bundle.Date(lang, t) },
		DateTime:  func(t time.Time) string { return bundle.DateTime(lang, t) },
	}
}

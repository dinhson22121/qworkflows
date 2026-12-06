package web

import (
	"net/http"

	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

type Page struct {
	Lang      string
	Title     string
	BodyClass string
	Scripts   []string
	T         func(key string, args ...any) string
}

func NewPage(bundle *i18n.Bundle, r *http.Request, titleKey, bodyClass string, scripts ...string) Page {
	lang := i18n.FromRequest(r)
	translate := func(key string, args ...any) string { return bundle.T(lang, key, args...) }
	return Page{Lang: string(lang), Title: translate(titleKey), BodyClass: bodyClass, Scripts: scripts, T: translate}
}

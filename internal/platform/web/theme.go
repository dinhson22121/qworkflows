package web

import (
	"net/http"
	"strings"
)

type Theme string

const (
	ThemeCookieName = "qw_theme"

	ThemeSystem Theme = "system"
	ThemeLight  Theme = "light"
	ThemeDark   Theme = "dark"
)

var supportedThemes = []Theme{ThemeSystem, ThemeLight, ThemeDark}

func ParseTheme(raw string) (Theme, bool) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	for _, theme := range supportedThemes {
		if trimmed == string(theme) {
			return theme, true
		}
	}
	return "", false
}

func ThemeFromRequest(r *http.Request) Theme {
	if r == nil {
		return ThemeSystem
	}
	if cookie, err := r.Cookie(ThemeCookieName); err == nil {
		if theme, ok := ParseTheme(cookie.Value); ok {
			return theme
		}
	}
	return ThemeSystem
}

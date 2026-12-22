package api

import (
	"net/http"
	"time"

	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	sessionCookieName    = "qw_session"
	loginCookieName      = "qw_login"
	securePrefix         = "__Host-"
	cookiePath           = "/"
	languageCookieMaxAge = 365 * 24 * 60 * 60
	clearCookieMaxAge    = -1
)

type cookieSet struct {
	secure bool
}

func (c cookieSet) name(base string) string {
	if c.secure {
		return securePrefix + base
	}
	return base
}

func (c cookieSet) cookie(name, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     cookiePath,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   c.secure,
		SameSite: http.SameSiteLaxMode,
	}
}

func (c cookieSet) setLogin(w http.ResponseWriter, sealed string) {
	maxAge := int(domain.LoginAttemptTTL / time.Second)
	http.SetCookie(w, c.cookie(c.name(loginCookieName), sealed, maxAge))
}

func (c cookieSet) loginToken(r *http.Request) string {
	return c.value(r, loginCookieName)
}

func (c cookieSet) clearLogin(w http.ResponseWriter) {
	http.SetCookie(w, c.cookie(c.name(loginCookieName), "", clearCookieMaxAge))
}

func (c cookieSet) setSession(w http.ResponseWriter, token string) {
	maxAge := int(domain.SessionTTL / time.Second)
	http.SetCookie(w, c.cookie(c.name(sessionCookieName), token, maxAge))
}

func (c cookieSet) clearSession(w http.ResponseWriter) {
	http.SetCookie(w, c.cookie(c.name(sessionCookieName), "", clearCookieMaxAge))
}

func (c cookieSet) sessionToken(r *http.Request) string {
	return c.value(r, sessionCookieName)
}

func (c cookieSet) value(r *http.Request, base string) string {
	cookie, err := r.Cookie(c.name(base))
	if err != nil {
		return ""
	}
	return cookie.Value
}

func (c cookieSet) setLanguage(w http.ResponseWriter, lang i18n.Lang) {
	http.SetCookie(w, c.cookie(i18n.CookieName, string(lang), languageCookieMaxAge))
}

func (c cookieSet) setTheme(w http.ResponseWriter, theme web.Theme) {
	http.SetCookie(w, c.cookie(web.ThemeCookieName, string(theme), languageCookieMaxAge))
}

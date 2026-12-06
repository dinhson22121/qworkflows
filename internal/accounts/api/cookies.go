package api

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

const (
	sessionCookieName    = "qw_session"
	loginCookieName      = "qw_login"
	securePrefix         = "__Host-"
	cookiePath           = "/"
	loginCookieMaxAge    = 10 * 60
	languageCookieMaxAge = 365 * 24 * 60 * 60
	clearCookieMaxAge    = -1
)

type cookieSet struct {
	secure bool
}

type loginCookie struct {
	State    string `json:"s"`
	Nonce    string `json:"n"`
	Verifier string `json:"v"`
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

func (c cookieSet) setLogin(w http.ResponseWriter, attempt domain.LoginAttempt) error {
	raw, err := json.Marshal(loginCookie{State: attempt.State, Nonce: attempt.Nonce, Verifier: attempt.CodeVerifier})
	if err != nil {
		return fmt.Errorf("marshal login cookie: %w", err)
	}
	http.SetCookie(w, c.cookie(c.name(loginCookieName), base64.RawURLEncoding.EncodeToString(raw), loginCookieMaxAge))
	return nil
}

func (c cookieSet) readLogin(r *http.Request) (domain.LoginAttempt, bool) {
	cookie, err := r.Cookie(c.name(loginCookieName))
	if err != nil {
		return domain.LoginAttempt{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil {
		return domain.LoginAttempt{}, false
	}
	var stored loginCookie
	if err := json.Unmarshal(raw, &stored); err != nil {
		return domain.LoginAttempt{}, false
	}
	return domain.LoginAttempt{State: stored.State, Nonce: stored.Nonce, CodeVerifier: stored.Verifier}, true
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
	cookie, err := r.Cookie(c.name(sessionCookieName))
	if err != nil {
		return ""
	}
	return cookie.Value
}

func (c cookieSet) setLanguage(w http.ResponseWriter, lang i18n.Lang) {
	http.SetCookie(w, c.cookie(i18n.CookieName, string(lang), languageCookieMaxAge))
}

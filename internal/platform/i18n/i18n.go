package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
)

//go:embed locales/*.json
var localeFiles embed.FS

type Lang string

const (
	VI Lang = "vi"
	EN Lang = "en"

	CookieName  = "qw_lang"
	DefaultLang = VI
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
	for _, part := range strings.Split(header, ",") {
		tag, _, _ := strings.Cut(strings.TrimSpace(part), ";")
		primary, _, _ := strings.Cut(tag, "-")
		if l, ok := Parse(primary); ok {
			return l
		}
	}
	return DefaultLang
}

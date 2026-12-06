package i18n

import (
	"net/http/httptest"
	"reflect"
	"testing"
)

func mustLoad(t *testing.T) *Bundle {
	t.Helper()
	b, err := Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	return b
}

func TestLocalesHaveIdenticalKeySets(t *testing.T) {
	b := mustLoad(t)

	if !reflect.DeepEqual(b.Keys(VI), b.Keys(EN)) {
		t.Fatalf("key sets differ:\nvi=%v\nen=%v", b.Keys(VI), b.Keys(EN))
	}
}

func TestTranslateFallsBackToDefaultThenKey(t *testing.T) {
	b := mustLoad(t)
	b.messages[VI]["only.vi"] = "chỉ vi"

	cases := []struct {
		lang Lang
		key  string
		want string
	}{
		{EN, "login.google", "Sign in with Google"},
		{EN, "only.vi", "chỉ vi"},
		{EN, "missing.key", "missing.key"},
	}
	for _, c := range cases {
		if got := b.T(c.lang, c.key); got != c.want {
			t.Errorf("T(%s,%s)=%q want %q", c.lang, c.key, got, c.want)
		}
	}
}

func TestTranslateFormatsArguments(t *testing.T) {
	b := mustLoad(t)

	if got := b.T(EN, "login.denied.body", "a@b.c"); got != "a@b.c is not on the allowlist. Ask the machine owner to add it to the config." {
		t.Fatalf("got %q", got)
	}
}

func TestFromRequestPrefersCookieThenAcceptLanguage(t *testing.T) {
	cases := []struct {
		name, cookie, accept string
		want                 Lang
	}{
		{"cookie wins", "en", "vi", EN},
		{"invalid cookie falls to header", "xx", "en-US,en;q=0.9", EN},
		{"header vietnamese", "", "vi-VN,vi;q=0.9", VI},
		{"unsupported header defaults", "", "fr-FR", DefaultLang},
		{"no header defaults", "", "", DefaultLang},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			if c.cookie != "" {
				r.Header.Set("Cookie", CookieName+"="+c.cookie)
			}
			r.Header.Set("Accept-Language", c.accept)

			if got := FromRequest(r); got != c.want {
				t.Fatalf("got %s want %s", got, c.want)
			}
		})
	}
}

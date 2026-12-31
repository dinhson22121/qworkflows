package i18n

import (
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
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
	b.messages[EN]["only.en"] = "only en"

	cases := []struct {
		lang Lang
		key  string
		want string
	}{
		{EN, "login.google", "Sign in with Google"},
		{VI, "only.en", "only en"},
		{VI, "missing.key", "missing.key"},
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
		{"higher quality wins", "", "en;q=0.1, vi;q=0.9", VI},
		{"missing quality defaults to 1", "", "vi;q=0.9, en", EN},
		{"tie keeps header order vi first", "", "vi;q=0.8, en;q=0.8", VI},
		{"tie keeps header order en first", "", "en;q=0.8, vi;q=0.8", EN},
		{"invalid quality treated as absent", "", "en;q=abc, vi;q=0.2", VI},
		{"out of range quality treated as absent", "", "en;q=1.5, vi;q=0.2", VI},
		{"negative quality treated as absent", "", "en;q=-0.1, vi;q=0.2", VI},
		{"zero quality never chosen", "", "en;q=0, vi;q=0.1", VI},
		{"zero quality vi falls back to english", "", "vi;q=0", EN},
		{"wildcard chooses nothing by itself", "", "*;q=1.0", EN},
		{"unsupported header defaults to english", "", "fr-FR", EN},
		{"no header defaults to english", "", "", EN},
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

func TestNumberUsesLocaleSeparators(t *testing.T) {
	b := mustLoad(t)
	cases := []struct {
		lang Lang
		n    int64
		want string
	}{
		{VI, 73200, "73.200"}, {EN, 73200, "73,200"}, {VI, 999, "999"}, {EN, 1234567, "1,234,567"}, {VI, 0, "0"}, {EN, -4200, "-4,200"}, {VI, 1000, "1.000"},
	}
	for _, c := range cases {
		if got := b.Number(c.lang, c.n); got != c.want {
			t.Errorf("Number(%s,%d)=%q want %q", c.lang, c.n, got, c.want)
		}
	}
}

func TestCompactFormatsLargeNumbersByLocaleWithout1000K(t *testing.T) {
	b := mustLoad(t)
	cases := []struct {
		name string
		lang Lang
		n    int64
		want string
	}{
		{"zero", EN, 0, "0"},
		{"under 1000 en", EN, 999, "999"},
		{"under 1000 vi", VI, 999, "999"},
		{"thousands en", EN, 12300, "12.3K"},
		{"thousands vi", VI, 12300, "12,3K"},
		{"promotes 999950 to 1.0M en", EN, 999950, "1.0M"},
		{"promotes 999950 to 1,0M vi", VI, 999950, "1,0M"},
		{"millions en", EN, 326219118, "326.2M"},
		{"millions vi", VI, 326219118, "326,2M"},
		{"billions en", EN, 1200000000, "1.2B"},
		{"billions vi", VI, 1200000000, "1,2B"},
		{"negative thousands en", EN, -1500, "-1.5K"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := b.Compact(c.lang, c.n); got != c.want {
				t.Errorf("Compact(%s,%d)=%q want %q", c.lang, c.n, got, c.want)
			}
		})
	}
}

func TestCountUsesSingularAndPlural(t *testing.T) {
	b := mustLoad(t)
	if got := b.Count(EN, 1, "count.agent.one", "count.agent.other"); got != "1 agent" {
		t.Errorf("Count(EN, 1) = %q", got)
	}
	if got := b.Count(EN, 2, "count.agent.one", "count.agent.other"); got != "2 agents" {
		t.Errorf("Count(EN, 2) = %q", got)
	}
	if got := b.Count(VI, 1, "count.agent.one", "count.agent.other"); got != "1 agent" {
		t.Errorf("Count(VI, 1) = %q", got)
	}
}

func TestDurationIsTranslated(t *testing.T) {
	b := mustLoad(t)
	cases := []struct {
		lang Lang
		d    time.Duration
		want string
	}{
		{VI, 2*time.Hour + 14*time.Minute, "2 giờ 14 phút"},
		{EN, 2*time.Hour + 14*time.Minute, "2h 14m"},
		{VI, 9 * time.Minute, "9 phút"},
		{EN, 59 * time.Second, "59s"},
		{VI, -time.Second, "0 giây"},
	}
	for _, c := range cases {
		if got := b.Duration(c.lang, c.d); got != c.want {
			t.Errorf("Duration(%s,%v)=%q want %q", c.lang, c.d, got, c.want)
		}
	}
}

func TestMoneyAndClock(t *testing.T) {
	b := mustLoad(t)
	at := time.Date(2026, 1, 2, 20, 31, 0, 0, time.Local)

	if b.Money(VI, 1.724) != "$1.72" || b.Clock(EN, at) != "20:31" {
		t.Fatalf("money=%q clock=%q", b.Money(VI, 1.724), b.Clock(EN, at))
	}
}

func TestDateFormatsFollowLocale(t *testing.T) {
	b := mustLoad(t)
	at := time.Date(2026, 12, 6, 20, 31, 0, 0, time.Local)

	cases := []struct {
		lang Lang
		got  string
		want string
	}{
		{VI, b.Date(VI, at), "06/12/2026"},
		{EN, b.Date(EN, at), "12/06/2026"},
		{VI, b.DateTime(VI, at), "06/12/2026 20:31"},
		{EN, b.DateTime(EN, at), "12/06/2026 20:31"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s: got %q want %q", c.lang, c.got, c.want)
		}
	}
}

package api

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
)

var (
	inlineScriptTag = regexp.MustCompile(`(?i)<script(\s[^>]*)?>`)
	externalScript  = regexp.MustCompile(`(?i)<script\b[^>]*\ssrc=`)
)

func renderOverview(t *testing.T, ov application.Overview, target string, headers map[string]string) (*fakeOverview, string) {
	t.Helper()
	usecase := &fakeOverview{overview: ov}
	rec := get(t, newTestHandler(t, usecase), target, headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body: %s", rec.Code, rec.Body.String())
	}
	return usecase, rec.Body.String()
}

func TestOverviewRendersVietnameseByDefault(t *testing.T) {
	_, body := renderOverview(t, richOverview(), "/", map[string]string{"Accept-Language": "vi-VN,vi;q=0.9"})

	assertContains(t, body, "Phòng trống · không có agent đang chạy")
	assertContains(t, body, "thiếu số liệu")
	assertContains(t, body, "Xem hội thoại →")
	assertContains(t, body, "73.200")
	assertContains(t, body, "● Trực tiếp (stream)")
	assertContains(t, body, "Kiến trúc đang trống")
	assertContains(t, body, `<html lang="vi">`)
}

func TestOverviewRendersEnglishFromCookie(t *testing.T) {
	_, body := renderOverview(t, richOverview(), "/", map[string]string{
		"Cookie":          "qw_lang=en",
		"Accept-Language": "vi-VN",
	})

	assertContains(t, body, "73,200")
	assertContains(t, body, "View conversation →")
	assertContains(t, body, "Agents running")
	assertContains(t, body, "All running agents")
	assertContains(t, body, `<html lang="en">`)
}

func TestOverviewEscapesUntrustedTextInTaskAndBranch(t *testing.T) {
	_, body := renderOverview(t, richOverview(), "/", nil)

	escaped := "&lt;script&gt;alert(1)&lt;/script&gt;"
	if count := strings.Count(body, escaped); count < 3 {
		t.Fatalf("escaped payload appears %d times, want at least 3", count)
	}
	if strings.Contains(body, xssPayload) {
		t.Fatal("raw script payload leaked into the page")
	}
}

func TestOverviewOutputIsCSPCompatible(t *testing.T) {
	_, body := renderOverview(t, richOverview(), "/", nil)

	if strings.Contains(body, " style=") {
		t.Error("page contains a style attribute")
	}
	if strings.Contains(strings.ToLower(body), "<style") {
		t.Error("page contains a style element")
	}
	if inlineScriptTag.MatchString(body) && !externalScript.MatchString(body) {
		t.Error("page contains an inline script")
	}
	if !externalScript.MatchString(body) {
		t.Error("expected the external live.js script tag")
	}
}

func TestOverviewPassesRangeThroughAndDefaultsToLive(t *testing.T) {
	cases := []struct {
		name   string
		target string
		want   application.Range
	}{
		{"today", "/?range=today", application.RangeToday},
		{"week", "/?range=week", application.RangeWeek},
		{"live", "/?range=live", application.RangeLive},
		{"invalid falls back to live", "/?range=bogus", application.RangeLive},
		{"missing falls back to live", "/", application.RangeLive},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			usecase, _ := renderOverview(t, richOverview(), c.target, nil)

			if usecase.gotRange != c.want {
				t.Fatalf("range = %q, want %q", usecase.gotRange, c.want)
			}
			if !usecase.gotNow.Equal(testNow) {
				t.Fatalf("now = %v, want %v", usecase.gotNow, testNow)
			}
		})
	}
}

func TestOverviewMarksActiveRangeAndLanguage(t *testing.T) {
	_, body := renderOverview(t, richOverview(), "/?range=week", nil)

	assertContains(t, body, `href="/?range=week" aria-current="true"`)
	assertContains(t, body, `href="/?range=today">`)
	assertContains(t, body, `href="/auth/lang/vi" aria-current="true"`)
	assertContains(t, body, `href="/auth/lang/en">EN</a>`)
}

func TestOverviewShowsQgateDisconnectedWarning(t *testing.T) {
	ov := richOverview()
	ov.QgateConnected = false

	_, body := renderOverview(t, ov, "/", nil)

	assertContains(t, body, "qgate: không kết nối")
	assertContains(t, body, `class="is-warn"`)
}

func TestOverviewLinksOnlyAgentsWithIDs(t *testing.T) {
	_, body := renderOverview(t, richOverview(), "/", nil)

	assertContains(t, body, `href="/agents/agent-1"`)
	assertContains(t, body, `href="/agents/agent-2"`)
	if got := strings.Count(body, `href="/agents/`); got != 2 {
		t.Fatalf("agent links = %d, want 2 (qgate card has empty ID)", got)
	}
}

func TestOverviewRendersTableScrollWrapper(t *testing.T) {
	_, body := renderOverview(t, richOverview(), "/", nil)

	assertContains(t, body, `class="table-scroll"`)
	assertContains(t, body, `class="ov-table"`)
}

func TestOverviewLogoutIsPostForm(t *testing.T) {
	_, body := renderOverview(t, richOverview(), "/", nil)

	assertContains(t, body, `method="post" action="/auth/logout"`)
}

func TestOverviewRendersEmptyOverview(t *testing.T) {
	_, body := renderOverview(t, application.Overview{QgateConnected: true}, "/", nil)

	assertContains(t, body, "Tất cả đội có người")
	assertContains(t, body, `class="ov-page"`)
}

func assertContains(t *testing.T, body, want string) {
	t.Helper()
	if !strings.Contains(body, want) {
		t.Fatalf("body missing %q", want)
	}
}

func TestRegisterDefaultsClockWhenNowIsNil(t *testing.T) {
	usecase := &fakeOverview{overview: richOverview()}
	bundle := mustBundle(t)
	renderer := mustRenderer(t)
	mux := http.NewServeMux()
	Register(mux, Deps{Overview: usecase, Renderer: renderer, Bundle: bundle})

	rec := get(t, mux, "/", nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if usecase.gotNow.IsZero() {
		t.Fatal("expected a default clock value")
	}
}

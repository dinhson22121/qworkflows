package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

func TestAgentPageRendersForKnownAgentInLanguage(t *testing.T) {
	tests := []struct {
		name     string
		accept   string
		contains []string
	}{
		{
			name:   "vietnamese uses compact tokens with exact title and family avatar",
			accept: "vi",
			contains: []string{
				`>Đang chạy</span>`,
				`data-label-running="Đang chạy"`,
				`class="agent-avatar fam-opus"`,
				`title="1.235"`,
				`1,2K token`,
				`Chỉ xem · không gửi được tin cho agent`,
				`data-stream-url="/api/events?agent=agent-1"`,
				`data-label-lines="%d dòng (bấm để mở)"`,
				`href="/static/terminal.css"`,
				`src="/static/terminal.js"`,
				`<h1 class="agent-title" title="claude-opus-4">Opus 4 · qa-scan</h1>`,
				`Được giao bởi session-1`,
			},
		},
		{
			name:   "english uses compact tokens with exact title",
			accept: "en",
			contains: []string{
				`>Running</span>`,
				`title="1,235"`,
				`1.2K tokens`,
				`View only · you cannot message this agent`,
				`data-label-lines="%d lines (click to open)"`,
				`Delegated by session-1`,
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mux := newTestHandler(t, Deps{Get: fakeGet{details: map[string]application.AgentDetail{
				testAgentID: testDetail(),
			}}})

			rec := get(t, mux, "/agents/agent-1", "Accept-Language", tc.accept)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			body := rec.Body.String()
			for _, want := range tc.contains {
				if !strings.Contains(body, want) {
					t.Errorf("body missing %q", want)
				}
			}
		})
	}
}

func TestAgentPageEscapesDescription(t *testing.T) {
	detail := testDetail()
	detail.Summary.Description = `<script>alert(1)</script>`
	mux := newTestHandler(t, Deps{Get: fakeGet{details: map[string]application.AgentDetail{testAgentID: detail}}})

	rec := get(t, mux, "/agents/agent-1")

	body := rec.Body.String()
	if strings.Contains(body, "<script>alert(1)</script>") {
		t.Fatal("description was not escaped")
	}
	if !strings.Contains(body, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Fatal("escaped description missing")
	}
}

func TestAgentPageHeadingFallsBackToLead(t *testing.T) {
	detail := testDetail()
	detail.Summary.AgentType = ""
	detail.Summary.ParentID = ""
	detail.Summary.Status = string(domain.StatusFinished)
	mux := newTestHandler(t, Deps{Get: fakeGet{details: map[string]application.AgentDetail{testAgentID: detail}}})

	rec := get(t, mux, "/agents/agent-1", "Accept-Language", "en")

	body := rec.Body.String()
	if !strings.Contains(body, "Opus 4 · lead") || !strings.Contains(body, `>Finished</span>`) {
		t.Fatalf("lead heading or finished status missing in body")
	}
	if strings.Contains(body, "agent-parent") {
		t.Fatal("parent link rendered for lead agent")
	}
}

func TestAgentPageUnknownOrInvalidIDIsNotFound(t *testing.T) {
	tests := []struct {
		name   string
		target string
	}{
		{name: "unknown id", target: "/agents/missing"},
		{name: "id with disallowed characters", target: "/agents/bad%20id"},
		{name: "id longer than limit", target: "/agents/" + strings.Repeat("a", 129)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mux := newTestHandler(t, Deps{})

			rec := get(t, mux, tc.target)

			if rec.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want 404", rec.Code)
			}
		})
	}
}

func TestAvatarLetterUsesFirstRuneOrFallback(t *testing.T) {
	tests := []struct {
		name   string
		family string
		want   string
	}{
		{name: "empty family falls back to question mark", family: "", want: "?"},
		{name: "ascii family is uppercased", family: "opus", want: "O"},
		{name: "multibyte first rune is kept whole", family: "étoile", want: "É"},
		{name: "capitalized multibyte family", family: "Étoile", want: "É"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := avatarLetter(tc.family); got != tc.want {
				t.Fatalf("avatarLetter(%q) = %q, want %q", tc.family, got, tc.want)
			}
		})
	}
}

func TestAgentPageRendersAvatarForEmptyFamily(t *testing.T) {
	detail := testDetail()
	detail.Summary.ModelFamily = ""
	mux := newTestHandler(t, Deps{Get: fakeGet{details: map[string]application.AgentDetail{testAgentID: detail}}})

	rec := get(t, mux, "/agents/agent-1")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `aria-hidden="true">?</span>`) {
		t.Fatal("fallback avatar missing")
	}
}

func TestAgentPageRedactsDescriptionInSubtitle(t *testing.T) {
	detail := testDetail()
	detail.Summary.Description = "rotate " + testSecret
	mux := newTestHandler(t, Deps{Get: fakeGet{details: map[string]application.AgentDetail{testAgentID: detail}}})

	rec := get(t, mux, "/agents/agent-1")

	if strings.Contains(rec.Body.String(), testSecret) {
		t.Fatal("description secret leaked into page subtitle")
	}
}

func TestAgentPageHeadingFallsBackToFamilyWithoutModelID(t *testing.T) {
	detail := testDetail()
	detail.Summary.Model = ""
	mux := newTestHandler(t, Deps{Get: fakeGet{details: map[string]application.AgentDetail{testAgentID: detail}}})

	rec := get(t, mux, "/agents/agent-1")

	if !strings.Contains(rec.Body.String(), `<h1 class="agent-title" title="">Opus · qa-scan</h1>`) {
		t.Fatal("heading did not fall back to the family name")
	}
}

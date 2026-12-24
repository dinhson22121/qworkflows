package api

import (
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

func testPage(t *testing.T, lang i18n.Lang) web.Page {
	t.Helper()
	bundle, err := i18n.Load()
	if err != nil {
		t.Fatalf("load bundle: %v", err)
	}
	return web.Page{
		Lang:    string(lang),
		T:       func(key string, args ...any) string { return bundle.T(lang, key, args...) },
		Num:     func(n int64) string { return bundle.Number(lang, n) },
		Compact: func(n int64) string { return bundle.Compact(lang, n) },
		Count:   func(n int, oneKey, otherKey string) string { return bundle.Count(lang, n, oneKey, otherKey) },
		Money: func(usd float64) string {
			return bundle.Money(lang, usd)
		},
		Dur: func(d time.Duration) string { return bundle.Duration(lang, d) },
	}
}

func TestFamilyClassMapsKnownFamiliesAndFallsBackToOther(t *testing.T) {
	cases := map[string]string{
		"opus":    famOpus,
		"Sonnet":  famSonnet,
		" haiku ": famHaiku,
		"":        famOther,
		"gpt":     famOther,
	}
	for family, want := range cases {
		if got := familyClass(family); got != want {
			t.Errorf("familyClass(%q) = %q, want %q", family, got, want)
		}
	}
}

func TestFamilyLabelAndInitial(t *testing.T) {
	if got := familyLabel("opus"); got != "Opus" {
		t.Errorf("familyLabel = %q", got)
	}
	if got := familyLabel("  "); got != "" {
		t.Errorf("familyLabel(blank) = %q", got)
	}
	if got := initialOf("sonnet"); got != "S" {
		t.Errorf("initialOf = %q", got)
	}
	if got := initialOf(""); got != unknownGlyph {
		t.Errorf("initialOf(blank) = %q", got)
	}
}

func TestPctClassClampsToRange(t *testing.T) {
	cases := map[int]string{-5: "pct-0", 0: "pct-0", 42: "pct-42", 100: "pct-100", 150: "pct-100"}
	for percent, want := range cases {
		if got := pctClass(percent); got != want {
			t.Errorf("pctClass(%d) = %q, want %q", percent, got, want)
		}
	}
}

func TestAgentHrefEscapesIdentifier(t *testing.T) {
	if got := agentHref("a/b c"); got != "/agents/a%2Fb%20c" {
		t.Fatalf("agentHref = %q", got)
	}
}

func TestJoinNonEmptyAndFirstNonEmpty(t *testing.T) {
	if got := joinNonEmpty(" · ", "a", "", "b"); got != "a · b" {
		t.Errorf("joinNonEmpty = %q", got)
	}
	if got := firstNonEmpty("", "x", "y"); got != "x" {
		t.Errorf("firstNonEmpty = %q", got)
	}
	if got := firstNonEmpty(); got != "" {
		t.Errorf("firstNonEmpty() = %q", got)
	}
}

func TestTypeAndSourceLabelsFallBackToRawValue(t *testing.T) {
	page := testPage(t, i18n.EN)

	if got := typeLabel(page, "code-reviewer"); got != "Code review" {
		t.Errorf("typeLabel(code-reviewer) = %q", got)
	}
	if got := typeLabel(page, agentTypeSelf); got != page.T("agent.type.general-purpose") {
		t.Errorf("typeLabel(self) = %q, want the generic label", got)
	}
	if got := typeLabel(page, "unknown-type"); got != "unknown-type" {
		t.Errorf("typeLabel fallback = %q", got)
	}
	if got := sourceLabel(page, "claude_code"); got != "Claude Code" {
		t.Errorf("sourceLabel = %q", got)
	}
	if got := sourceLabel(page, "sandbox 61"); got != "sandbox 61" {
		t.Errorf("sourceLabel fallback = %q", got)
	}
}

func TestStageClassAndPrefixes(t *testing.T) {
	cases := map[application.StageState]string{
		application.StageDone:    classStageDone,
		application.StageNow:     classStageNow,
		application.StageFailed:  classStageFailed,
		application.StageSkipped: classStageSkipped,
		application.StageTodo:    classStageTodo,
		"unexpected":             classStageTodo,
	}
	for state, want := range cases {
		if got := stageClass(state); got != want {
			t.Errorf("stageClass(%q) = %q, want %q", state, got, want)
		}
	}
	page := testPage(t, i18n.VI)
	views := stageViews(page, []application.Stage{{Key: "code", State: application.StageDone}, {Key: "ci", State: application.StageFailed}, {Key: "merge", State: application.StageTodo}})
	if views[0].Label != "✓ Code" || views[1].Label != "✗ CI" || views[2].Label != "Merge" {
		t.Errorf("stage labels = %+v", views)
	}
}

func TestAgentModelLabelShowsStartingOnlyWhenModelIsEmpty(t *testing.T) {
	en := testPage(t, i18n.EN)
	vi := testPage(t, i18n.VI)

	if got := agentModelLabel(en, "", "other"); got != "Starting" {
		t.Errorf("empty model EN = %q, want Starting", got)
	}
	if got := agentModelLabel(vi, "", "other"); got != "Đang khởi động" {
		t.Errorf("empty model VI = %q, want Đang khởi động", got)
	}
	if got := agentModelLabel(en, "", ""); got != "Starting" {
		t.Errorf("empty model & family EN = %q, want Starting", got)
	}
	if got := agentModelLabel(en, "custom-llm", "other"); got != "Other" {
		t.Errorf("unknown non-empty model = %q, want Other", got)
	}
	if got := agentModelLabel(en, "claude-opus-4-6", "opus"); got != "Opus 4.6" {
		t.Errorf("known model = %q, want Opus 4.6", got)
	}
	if got := agentModelLabel(en, "gemini-4-neon-medium", "gemini"); got != "Gemini 4 Neon" {
		t.Errorf("gemini codename = %q, want Gemini 4 Neon", got)
	}
	if got := agentModelLabel(en, "claude-opus-4-6-thinking", "opus"); got != "Opus" {
		t.Errorf("unrecognized suffix = %q, want family Opus", got)
	}
}

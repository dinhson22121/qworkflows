package application

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/dinhson22121/qworkflows/internal/companion/domain"
)

type hidingRedactor struct{}

func (hidingRedactor) Redact(text string) string {
	return strings.ReplaceAll(text, "hidden-word", "[hidden]")
}

func talkAll(h *Harness, user string, messages ...string) {
	for _, message := range messages {
		NewTalk(h).Execute(context.Background(), TalkInput{User: user, Message: message, Lang: "vi"})
	}
}

func sentTurns(model *fakeModel) []domain.Turn {
	return model.reqs[len(model.reqs)-1].Messages
}

func contentRunes(turns []domain.Turn) int {
	total := 0
	for _, turn := range turns {
		total += utf8.RuneCountInString(turn.Content)
	}
	return total
}

func TestAFollowUpCarriesTheEarlierTurnsWithTheirRoles(t *testing.T) {
	model := &fakeModel{}
	h := mustHarness(HarnessConfig{Model: model})

	talkAll(h, "a", "mấy agent đang chạy?")
	talkAll(h, "b", "của người khác")
	talkAll(h, "a", "cái nào tốn nhất?")

	got := sentTurns(model)
	if len(got) != 3 || got[0].Role != domain.RoleUser || got[0].Content != "mấy agent đang chạy?" ||
		got[1].Role != domain.RoleAssistant || got[2].Content != "cái nào tốn nhất?" {
		t.Fatalf("turns = %+v", got)
	}
}

func TestEarlierTurnsAreAtMostSix(t *testing.T) {
	model := &fakeModel{}

	talkAll(mustHarness(HarnessConfig{Model: model}), "a", "m1", "m2", "m3", "m4", "m5")

	got := sentTurns(model)
	if len(got) != maxHistoryLines+1 || got[0].Content != "m2" {
		t.Fatalf("turns = %+v", got)
	}
}

func TestEarlierTurnsLoseTheOldestToStayShort(t *testing.T) {
	model := &fakeModel{}
	h := mustHarness(HarnessConfig{Model: model})
	long := func(mark string) string { return mark + strings.Repeat("ă", 500) }

	talkAll(h, "a", long("1"), long("2"), long("3"), "4")

	history := sentTurns(model)
	history = history[:len(history)-1]
	if contentRunes(history) > maxHistoryRunes || !strings.HasPrefix(history[len(history)-2].Content, "3") {
		t.Fatalf("history = %d runes %+v", contentRunes(history), history)
	}
}

func TestAHugeEarlierLineIsLeftOutWithEverythingOlder(t *testing.T) {
	model := &fakeModel{}

	talkAll(mustHarness(HarnessConfig{Model: model}), "a", strings.Repeat("ă", 2000), "next")

	got := sentTurns(model)
	if len(got) != 2 || got[0].Content != "done" || got[1].Content != "next" {
		t.Fatalf("turns = %d %d", len(got), contentRunes(got))
	}
}

func TestEarlierNoticesAreMarkedAndRedacted(t *testing.T) {
	model := &fakeModel{steps: []func(ModelRequest) (ModelResponse, error){say("agent chờ hidden-word", domain.Usage{})}}
	h := mustHarness(HarnessConfig{Model: model, Redactor: hidingRedactor{}})

	NewNotice(h).Execute(context.Background(), NoticeInput{User: "a", Lang: "vi", Events: []Event{{Kind: EventWaiting}}})
	talkAll(h, "a", "cái nào?")

	got := sentTurns(model)
	if len(got) != 2 || got[0].Role != domain.RoleAssistant || !strings.Contains(got[0].Content, `source="earlier notice"`) || strings.Contains(got[0].Content, "hidden-word") {
		t.Fatalf("turns = %+v", got)
	}
}

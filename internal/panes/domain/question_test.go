package domain

import (
	"slices"
	"strings"
	"testing"
)

const claudeEditQuestion = `⏺ Update(main.go)
  ⎿  Added 2 lines

 Do you want to make this edit to main.go?
 ❯ 1. Yes
   2. Yes, allow all edits during this session (shift+tab)
   3. No, and tell Claude what to do differently (esc)
`

const agyBoxQuestion = `
╭──────────────────────────────────────────╮
│ Allow this command to run?               │
│ ❯ 1. Allow once                          │
│   2. Allow always                        │
│   3. Deny                                │
╰──────────────────────────────────────────╯
`

const claudeAnswerWithList = `Here are the steps:
1. Fetch the branch
2. Run the build
3. Run the tests

Tell me which one to start with.
`

const claudeAnswerWithInputLine = `> 1. foo
Sure, I will do that.
`

const claudeNoQuestion = "Done.\n\n> "

func TestQuestionDetectsChoiceBlocks(t *testing.T) {
	if Question(claudeEditQuestion) == "" {
		t.Fatal("Claude Code edit prompt not detected")
	}
	if Question(agyBoxQuestion) == "" {
		t.Fatal("boxed agy prompt not detected")
	}
}

func TestQuestionIsEmptyWithoutCursoredChoices(t *testing.T) {
	cases := map[string]string{
		"numbered answer without cursor": claudeAnswerWithList,
		"single input line":              claudeAnswerWithInputLine,
		"plain screen":                   claudeNoQuestion,
		"empty screen":                   "",
		"only blank lines":               "\n\n  \n",
	}
	for name, screen := range cases {
		if got := Question(screen); got != "" {
			t.Errorf("%s: Question() = %q, want empty", name, got)
		}
	}
}

func TestQuestionDetectsYesNoAtTheEnd(t *testing.T) {
	for _, screen := range []string{
		"Overwrite the file? (y/n)",
		"Continue [Y/n]\n",
		"Delete the branch [y/N]  \n\n",
	} {
		if Question(screen) == "" {
			t.Errorf("Question(%q) = empty, want a question", screen)
		}
	}
	if Question("(y/n) was printed earlier\nall done\n") != "" {
		t.Error("yes/no in the middle of the screen must not count")
	}
}

func TestQuestionIdChangesWhenTheCursorMoves(t *testing.T) {
	first := Question(claudeEditQuestion)
	moved := strings.Replace(claudeEditQuestion, "❯ 1. Yes", "  1. Yes", 1)
	moved = strings.Replace(moved, "2. Yes, allow", "❯ 2. Yes, allow", 1)

	if got := Question(moved); got == "" || got == first {
		t.Errorf("moved cursor id = %q, first = %q; want a different non-empty id", got, first)
	}
}

func TestQuestionIdIsStableForTheSameScreen(t *testing.T) {
	first, second := Question(claudeEditQuestion), Question(claudeEditQuestion)
	if first != second {
		t.Fatal("same screen gave different ids")
	}
}

func TestQuestionIdIgnoresLinesBelowTheCursor(t *testing.T) {
	withFooter := claudeEditQuestion + "\n  Esc to cancel · Tab to amend\n"
	if Question(withFooter) != Question(claudeEditQuestion) {
		t.Error("footer below the options changed the question id")
	}
}

func TestQuestionIgnoresOldQuestionsScrolledAway(t *testing.T) {
	old := claudeEditQuestion + strings.Repeat("output line\n", questionWindowLines)
	if Question(old) != "" {
		t.Error("question outside the window still detected")
	}
}

func TestQuestionNeedsAtLeastTwoChoicesInARun(t *testing.T) {
	screen := "Pick one\n ❯ 3. Only third\n"
	if Question(screen) != "" {
		t.Error("single option with cursor must not count")
	}
}

const agyCommandQuestion = `Requesting permission for:
   unset TMUX TMUX_PANE...
Run this command?
> 1. Yes, run command
  2. Yes, and always allow in this conversation for commands that start with
'unset TMUX T...'
  3. No, cancel
  ↑/↓ Navigate · tab Amend · ctrl+g edit/expand command
esc to cancel         auto · medium · 1 needs you
`

const inputRule = "────────────────────────────── claude-pro ─\n"

func TestQuestionDetectsAgyPromptWithWrappedOptions(t *testing.T) {
	if Question(agyCommandQuestion) == "" {
		t.Fatal("agy command prompt not detected")
	}
}

func TestQuestionIgnoresNumberedListsOfTheUser(t *testing.T) {
	box := inputRule + "❯ \n" + inputRule + "  auto mode on\n"
	cases := map[string]string{
		"sent message above the input box": "❯ 1. build\n  2. test\n\n⏺ Working\n" + box,
		"draft inside the input box":       "⏺ Done\n" + inputRule + "❯ 1. build\n  2. test\n" + inputRule,
	}
	for name, screen := range cases {
		if got := Question(screen); got != "" {
			t.Errorf("%s: Question() = %q, want empty", name, got)
		}
	}
}

func TestQuestionIdChangesWithTheChoicesBelowTheCursor(t *testing.T) {
	other := strings.Replace(claudeEditQuestion, "3. No", "3. Never", 1)
	if Question(other) == Question(claudeEditQuestion) {
		t.Error("different choices gave the same id")
	}
}

func TestQuestionOffersOnlyItsOwnKeys(t *testing.T) {
	cases := map[string][]Key{
		"1. Fetch\n2. Build\n3. Test\nDone.\n\nDeploy?\n❯ 1. Proceed\n  2. Cancel\n": {KeyUp, KeyDown, KeyEnter, "1", "2"},
		"Overwrite the file? (y/n)": {KeyYes, KeyNo, KeyEnter},
		agyCommandQuestion:          {KeyUp, KeyDown, KeyEnter, "1", "2", "3"},
		claudeNoQuestion:            nil,
	}
	for screen, want := range cases {
		if got := ReadQuestion(screen).Keys; !slices.Equal(got, want) {
			t.Errorf("keys = %v, want %v for:\n%s", got, want, screen)
		}
	}
}

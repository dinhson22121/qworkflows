package domain

import (
	"strings"
	"testing"
)

func questionInput(questions ...any) map[string]any {
	return map[string]any{"questions": questions}
}

func validQuestion() map[string]any {
	return map[string]any{
		"question": "Deploy to prod?",
		"header":   "Deploy",
		"options": []any{
			map[string]any{"label": "Yes", "description": "ship it"},
			map[string]any{"label": "No"},
		},
	}
}

func TestParseQuestionsAcceptsKnownForm(t *testing.T) {
	questions, ok := ParseQuestions(questionInput(validQuestion()))

	if !ok || len(questions) != 1 {
		t.Fatalf("ParseQuestions() ok=%v questions=%+v", ok, questions)
	}
	q := questions[0]
	if q.Text != "Deploy to prod?" || q.Header != "Deploy" || q.MultiSelect || len(q.Options) != 2 {
		t.Fatalf("question = %+v", q)
	}
	if q.Options[0] != (QuestionOption{Label: "Yes", Description: "ship it"}) || q.Options[1].Label != "No" {
		t.Fatalf("options = %+v", q.Options)
	}
}

func TestParseQuestionsReadsMultiSelect(t *testing.T) {
	question := validQuestion()
	question["multiSelect"] = true

	questions, ok := ParseQuestions(questionInput(question))

	if !ok || !questions[0].MultiSelect {
		t.Fatalf("ParseQuestions() ok=%v questions=%+v", ok, questions)
	}
}

func TestParseQuestionsRejectsUnknownForm(t *testing.T) {
	withKey := func(key string, value any) map[string]any {
		question := validQuestion()
		question[key] = value
		return question
	}
	withOption := func(option map[string]any) map[string]any {
		question := validQuestion()
		question["options"] = []any{option, map[string]any{"label": "No"}}
		return question
	}
	manyOptions := make([]any, maxOptions+1)
	for i := range manyOptions {
		manyOptions[i] = map[string]any{"label": "x"}
	}
	manyQuestions := make([]any, maxQuestions+1)
	for i := range manyQuestions {
		manyQuestions[i] = validQuestion()
	}
	tests := map[string]map[string]any{
		"extra top-level key":  {"questions": []any{validQuestion()}, "answers": map[string]any{}},
		"no questions":         questionInput(),
		"not a list":           {"questions": "Deploy?"},
		"too many questions":   {"questions": manyQuestions},
		"string question":      questionInput("Deploy?"),
		"empty question text":  questionInput(withKey("question", "")),
		"numeric question":     questionInput(withKey("question", 1.0)),
		"extra question key":   questionInput(withKey("placeholder", "x")),
		"non bool multi":       questionInput(withKey("multiSelect", "true")),
		"non string header":    questionInput(withKey("header", 3.0)),
		"one option":           questionInput(withKey("options", []any{map[string]any{"label": "Yes"}})),
		"too many options":     questionInput(withKey("options", manyOptions)),
		"option without label": questionInput(withOption(map[string]any{"description": "x"})),
		"option extra key":     questionInput(withOption(map[string]any{"label": "Yes", "value": "y"})),
		"option label number":  questionInput(withOption(map[string]any{"label": 1.0})),
	}
	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			if _, ok := ParseQuestions(input); ok {
				t.Fatalf("ParseQuestions() accepted %v", input)
			}
		})
	}
}

func TestParseQuestionsEscapesHiddenCharacters(t *testing.T) {
	question := validQuestion()
	question["question"] = "Deploy\u202Eto prod?"

	questions, ok := ParseQuestions(questionInput(question))

	if !ok || strings.ContainsRune(questions[0].Text, '\u202E') || !strings.Contains(questions[0].Text, `\u202E`) {
		t.Fatalf("question text not escaped: %+v ok=%v", questions, ok)
	}
}

func TestValidateAnswersNeedsOneNonEmptyAnswerPerQuestion(t *testing.T) {
	questions, _ := ParseQuestions(questionInput(validQuestion(), validQuestion()))

	if !ValidateAnswers(questions, []string{"Yes", "No"}) {
		t.Fatal("two answers for two questions must be valid")
	}
	if ValidateAnswers(questions, []string{"Yes"}) {
		t.Fatal("missing answer must be invalid")
	}
	if ValidateAnswers(questions, []string{"Yes", "   "}) {
		t.Fatal("blank answer must be invalid")
	}
	if ValidateAnswers(questions, []string{"Yes", strings.Repeat("é", maxAnswerRunes+1)}) {
		t.Fatal("too long answer must be invalid")
	}
}

func TestAnsweredMessagePairsEachQuestionWithItsAnswer(t *testing.T) {
	questions, _ := ParseQuestions(questionInput(validQuestion(), validQuestion()))

	got := AnsweredMessage(questions, []string{"Yes", "staging first"})

	want := "The user answered: Deploy to prod?: Yes; Deploy to prod?: staging first"
	if got != want {
		t.Fatalf("AnsweredMessage() = %q, want %q", got, want)
	}
}

func TestClassifyAskUserQuestionAlwaysAsks(t *testing.T) {
	tests := []struct {
		name  string
		input map[string]any
	}{
		{"known form", questionInput(validQuestion())},
		{"unknown form", map[string]any{"questions": "Deploy?", "answers": map[string]any{"0": "yes"}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			verdict := Classify(ToolRequest{ToolName: QuestionTool, Input: tc.input}, t.TempDir())

			if verdict.Decision != DecisionAsk {
				t.Fatalf("Classify() = %+v, want ask", verdict)
			}
		})
	}
}

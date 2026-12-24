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

func multiQuestion() map[string]any {
	question := validQuestion()
	question["question"] = "Which checks should run?"
	question["multiSelect"] = true
	question["options"] = []any{
		map[string]any{"label": "Unit"},
		map[string]any{"label": "E2E"},
		map[string]any{"label": "Lint"},
	}
	return question
}

func TestParseQuestionsKeepsOriginalText(t *testing.T) {
	question := validQuestion()
	question["question"] = "Deploy\u202Eto prod?"

	questions, ok := ParseQuestions(questionInput(question))

	if !ok || questions[0].Text != "Deploy\u202Eto prod?" {
		t.Fatalf("parsed text = %+v ok=%v, want the original text", questions, ok)
	}
}

func TestEscapedQuestionsEscapesEveryDisplayedText(t *testing.T) {
	question := validQuestion()
	question["question"] = "Deploy\u202Eto prod?"
	question["header"] = "Dep\u200Bloy"
	question["options"] = []any{
		map[string]any{"label": "Y\u202Ees", "description": "ship\u202Eit"},
		map[string]any{"label": "No"},
	}
	questions, _ := ParseQuestions(questionInput(question))

	shown := EscapedQuestions(questions)

	text := shown[0].Text + shown[0].Header + shown[0].Options[0].Label + shown[0].Options[0].Description
	if strings.ContainsAny(text, "\u202E\u200B") || !strings.Contains(text, `\u202E`) {
		t.Fatalf("displayed text not escaped: %+v", shown[0])
	}
}

func TestValidateAnswersAcceptsOneSelectionOrTextPerQuestion(t *testing.T) {
	questions, _ := ParseQuestions(questionInput(validQuestion(), multiQuestion()))

	valid := []QuestionAnswer{{Selected: []int{0}}, {Selected: []int{0, 2}, Text: "staging first"}}
	if !ValidateAnswers(questions, valid) {
		t.Fatal("selection plus text must be valid")
	}
	if !ValidateAnswers(questions, []QuestionAnswer{{Text: "maybe later"}, {Selected: []int{1}}}) {
		t.Fatal("free text alone must be valid")
	}
}

func TestValidateAnswersRejectsInventedOrBrokenAnswers(t *testing.T) {
	questions, _ := ParseQuestions(questionInput(validQuestion(), multiQuestion()))
	tests := map[string][]QuestionAnswer{
		"wrong count":         {{Selected: []int{0}}},
		"option out of range": {{Selected: []int{2}}, {Selected: []int{0}}},
		"negative option":     {{Selected: []int{-1}}, {Selected: []int{0}}},
		"duplicate option":    {{Selected: []int{0}}, {Selected: []int{1, 1}}},
		"two picks single":    {{Selected: []int{0, 1}}, {Selected: []int{0}}},
		"nothing chosen":      {{}, {Selected: []int{0}}},
		"blank text only":     {{Text: "   "}, {Selected: []int{0}}},
		"text too long":       {{Text: strings.Repeat("é", maxAnswerRunes+1)}, {Selected: []int{0}}},
	}
	for name, answers := range tests {
		t.Run(name, func(t *testing.T) {
			if ValidateAnswers(questions, answers) {
				t.Fatalf("ValidateAnswers accepted %+v", answers)
			}
		})
	}
}

func TestAnsweredMessageUsesOriginalLabelsAndText(t *testing.T) {
	questions, _ := ParseQuestions(questionInput(validQuestion(), multiQuestion()))

	got := AnsweredMessage(questions, []QuestionAnswer{{Selected: []int{0}}, {Selected: []int{2, 0}, Text: " staging first "}})

	want := "The user answered: Deploy to prod?: Yes; Which checks should run?: Unit, Lint, staging first"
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

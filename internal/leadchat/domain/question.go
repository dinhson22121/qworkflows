package domain

import (
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	QuestionTool      = "AskUserQuestion"
	reasonQuestion    = "question for the user requires an answer"
	questionsKey      = "questions"
	questionTextKey   = "question"
	questionHeaderKey = "header"
	questionOptsKey   = "options"
	questionMultiKey  = "multiSelect"
	optionLabelKey    = "label"
	optionDescKey     = "description"
	maxQuestions      = 4
	minOptions        = 2
	maxOptions        = 10
	maxAnswerRunes    = 8000
	answeredPrefix    = "The user answered: "
	answerSeparator   = "; "
	answerJoiner      = ", "
)

var (
	questionKeys = toSet(questionTextKey, questionHeaderKey, questionOptsKey, questionMultiKey)
	optionKeys   = toSet(optionLabelKey, optionDescKey)
)

type QuestionOption struct {
	Label       string
	Description string
}

type Question struct {
	Text        string
	Header      string
	Options     []QuestionOption
	MultiSelect bool
}

func ParseQuestions(input map[string]any) ([]Question, bool) {
	if len(input) != 1 {
		return nil, false
	}
	raw, ok := input[questionsKey].([]any)
	if !ok || len(raw) == 0 || len(raw) > maxQuestions {
		return nil, false
	}
	questions := make([]Question, 0, len(raw))
	for _, item := range raw {
		question, ok := parseQuestion(item)
		if !ok {
			return nil, false
		}
		questions = append(questions, question)
	}
	return questions, true
}

func parseQuestion(raw any) (Question, bool) {
	obj, ok := raw.(map[string]any)
	if !ok || !onlyKeys(obj, questionKeys) {
		return Question{}, false
	}
	text, ok := nonEmptyString(obj[questionTextKey])
	if !ok {
		return Question{}, false
	}
	header, ok := optionalString(obj, questionHeaderKey)
	if !ok {
		return Question{}, false
	}
	multi, ok := optionalBool(obj, questionMultiKey)
	if !ok {
		return Question{}, false
	}
	options, ok := parseOptions(obj[questionOptsKey])
	if !ok {
		return Question{}, false
	}
	return Question{Text: text, Header: header, Options: options, MultiSelect: multi}, true
}

func parseOptions(raw any) ([]QuestionOption, bool) {
	items, ok := raw.([]any)
	if !ok || len(items) < minOptions || len(items) > maxOptions {
		return nil, false
	}
	options := make([]QuestionOption, 0, len(items))
	for _, item := range items {
		obj, ok := item.(map[string]any)
		if !ok || !onlyKeys(obj, optionKeys) {
			return nil, false
		}
		label, ok := nonEmptyString(obj[optionLabelKey])
		if !ok {
			return nil, false
		}
		description, ok := optionalString(obj, optionDescKey)
		if !ok {
			return nil, false
		}
		options = append(options, QuestionOption{Label: label, Description: description})
	}
	return options, true
}

func onlyKeys(obj map[string]any, allowed map[string]bool) bool {
	for key := range obj {
		if !allowed[key] {
			return false
		}
	}
	return true
}

func nonEmptyString(raw any) (string, bool) {
	text, ok := raw.(string)
	return text, ok && strings.TrimSpace(text) != ""
}

func optionalString(obj map[string]any, key string) (string, bool) {
	raw, present := obj[key]
	if !present {
		return "", true
	}
	text, ok := raw.(string)
	return text, ok
}

func optionalBool(obj map[string]any, key string) (bool, bool) {
	raw, present := obj[key]
	if !present {
		return false, true
	}
	flag, ok := raw.(bool)
	return flag, ok
}

type QuestionAnswer struct {
	Selected []int
	Text     string
}

func EscapedQuestions(questions []Question) []Question {
	out := make([]Question, 0, len(questions))
	for _, q := range questions {
		options := make([]QuestionOption, 0, len(q.Options))
		for _, o := range q.Options {
			options = append(options, QuestionOption{Label: escapeHiddenChars(o.Label), Description: escapeHiddenChars(o.Description)})
		}
		out = append(out, Question{
			Text:        escapeHiddenChars(q.Text),
			Header:      escapeHiddenChars(q.Header),
			Options:     options,
			MultiSelect: q.MultiSelect,
		})
	}
	return out
}

func ValidateAnswers(questions []Question, answers []QuestionAnswer) bool {
	if len(answers) != len(questions) {
		return false
	}
	for i, answer := range answers {
		if !validAnswer(questions[i], answer) {
			return false
		}
	}
	return true
}

func validAnswer(question Question, answer QuestionAnswer) bool {
	if !validSelection(question, answer.Selected) {
		return false
	}
	text := strings.TrimSpace(answer.Text)
	return utf8.RuneCountInString(text) <= maxAnswerRunes && (len(answer.Selected) > 0 || text != "")
}

func validSelection(question Question, selected []int) bool {
	if len(selected) > 1 && !question.MultiSelect {
		return false
	}
	seen := map[int]bool{}
	for _, index := range selected {
		if index < 0 || index >= len(question.Options) || seen[index] {
			return false
		}
		seen[index] = true
	}
	return true
}

func answerText(question Question, answer QuestionAnswer) string {
	labels := make([]string, 0, len(answer.Selected)+1)
	for _, index := range slices.Sorted(slices.Values(answer.Selected)) {
		labels = append(labels, question.Options[index].Label)
	}
	if text := strings.TrimSpace(answer.Text); text != "" {
		labels = append(labels, text)
	}
	return strings.Join(labels, answerJoiner)
}

func AnsweredMessage(questions []Question, answers []QuestionAnswer) string {
	pairs := make([]string, 0, len(questions))
	for i, question := range questions {
		pairs = append(pairs, question.Text+": "+answerText(question, answers[i]))
	}
	return answeredPrefix + strings.Join(pairs, answerSeparator)
}

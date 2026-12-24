package domain

import (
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
	return Question{
		Text:        escapeHiddenChars(text),
		Header:      escapeHiddenChars(header),
		Options:     options,
		MultiSelect: multi,
	}, true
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
		options = append(options, QuestionOption{Label: escapeHiddenChars(label), Description: escapeHiddenChars(description)})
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

func ValidateAnswers(questions []Question, answers []string) bool {
	if len(answers) != len(questions) {
		return false
	}
	for _, answer := range answers {
		if strings.TrimSpace(answer) == "" || utf8.RuneCountInString(answer) > maxAnswerRunes {
			return false
		}
	}
	return true
}

func AnsweredMessage(questions []Question, answers []string) string {
	pairs := make([]string, 0, len(questions))
	for i, question := range questions {
		pairs = append(pairs, question.Text+": "+answers[i])
	}
	return answeredPrefix + strings.Join(pairs, answerSeparator)
}

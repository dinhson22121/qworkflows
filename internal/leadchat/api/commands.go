package api

import (
	"net/http"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

const (
	decisionAllow  = "allow"
	decisionDeny   = "deny"
	decisionAnswer = "answer"
)

type messageRequest struct {
	Text string `json:"text"`
}

type decisionRequest struct {
	Decision string       `json:"decision"`
	Answers  []answerJSON `json:"answers"`
}

type answerJSON struct {
	Selected []int  `json:"selected"`
	Text     string `json:"text"`
}

func (h handler) sendMessage(w http.ResponseWriter, r *http.Request, user string) {
	id, ok := leadIDFrom(r)
	if !ok {
		writeError(w, http.StatusBadRequest, codeInvalidID)
		return
	}
	var req messageRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := h.deps.Send.Execute(user, id, req.Text); err != nil {
		writeUseCaseError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handler) decide(w http.ResponseWriter, r *http.Request, user string) {
	id, ok := leadIDFrom(r)
	if !ok {
		writeError(w, http.StatusBadRequest, codeInvalidID)
		return
	}
	requestID, ok := requestIDFrom(r)
	if !ok {
		writeError(w, http.StatusBadRequest, codeInvalidID)
		return
	}
	var req decisionRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Decision == decisionAnswer {
		h.answer(w, user, id, requestID, answersFrom(req.Answers))
		return
	}
	allow, ok := parseDecision(req.Decision)
	if !ok {
		writeError(w, http.StatusBadRequest, codeInvalidDecision)
		return
	}
	if err := h.deps.Decide.Execute(user, id, requestID, allow); err != nil {
		writeUseCaseError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func answersFrom(raw []answerJSON) []domain.QuestionAnswer {
	out := make([]domain.QuestionAnswer, 0, len(raw))
	for _, a := range raw {
		out = append(out, domain.QuestionAnswer{Selected: a.Selected, Text: a.Text})
	}
	return out
}

func (h handler) answer(w http.ResponseWriter, user, id, requestID string, answers []domain.QuestionAnswer) {
	if err := h.deps.Answer.Execute(user, id, requestID, answers); err != nil {
		writeUseCaseError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func parseDecision(decision string) (allow bool, ok bool) {
	switch decision {
	case decisionAllow:
		return true, true
	case decisionDeny:
		return false, true
	}
	return false, false
}

func (h handler) stop(w http.ResponseWriter, r *http.Request, user string) {
	id, ok := leadIDFrom(r)
	if !ok {
		writeError(w, http.StatusBadRequest, codeInvalidID)
		return
	}
	if err := h.deps.Stop.Execute(user, id); err != nil {
		writeUseCaseError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

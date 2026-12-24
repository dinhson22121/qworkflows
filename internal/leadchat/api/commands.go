package api

import (
	"net/http"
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
	Decision string   `json:"decision"`
	Answers  []string `json:"answers"`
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
		h.answer(w, user, id, requestID, req.Answers)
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

func (h handler) answer(w http.ResponseWriter, user, id, requestID string, answers []string) {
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

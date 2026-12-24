package api

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/dinhson22121/qworkflows/internal/companion/application"
)

const maxRequestBodyBytes = 16 * 1024

type Handler struct {
	talk   *application.Talk
	notice *application.Notice
}

func NewHandler(talk *application.Talk, notice *application.Notice) *Handler {
	return &Handler{talk: talk, notice: notice}
}

func (h *Handler) HandleTalk(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h.talk == nil {
		http.Error(w, "companion unavailable", http.StatusServiceUnavailable)
		return
	}
	var req TalkRequest
	if err := decodeJSON(w, r, &req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	out := h.talk.Execute(r.Context(), application.TalkInput{
		Message: req.Message,
		Lang:    req.Lang,
	})
	writeJSON(w, http.StatusOK, toReplyDTO(out.Reply))
}

func (h *Handler) HandleNotice(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h.notice == nil {
		http.Error(w, "companion unavailable", http.StatusServiceUnavailable)
		return
	}
	var req NoticeRequest
	if err := decodeJSON(w, r, &req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	out := h.notice.Execute(r.Context(), application.NoticeInput{
		Events: toDomainEvents(req.Events, time.Now()),
		Lang:   req.Lang,
	})
	resp := NoticeResponse{
		Suppressed: out.Suppressed,
		EventCount: out.EventCount,
	}
	if !out.Suppressed {
		dto := toReplyDTO(out.Reply)
		resp.Reply = &dto
	}
	writeJSON(w, http.StatusOK, resp)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

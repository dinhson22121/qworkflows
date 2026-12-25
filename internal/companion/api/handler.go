package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dinhson22121/qworkflows/internal/companion/application"
)

const (
	MaxMessageRunes = 2000
	maxBodyBytes    = 16 * 1024
	turnTimeout     = 60 * time.Second
	writeMargin     = 5 * time.Second
	mediaJSON       = "application/json"

	codeOff         = "companion_off"
	codeBusy        = "companion_busy"
	codeInvalidJSON = "invalid_json"
	codeUnsupported = "unsupported_media_type"
	codeEmptyText   = "empty_text"
	codeTextTooLong = "text_too_long"
)

type Deps struct {
	Harness *application.Harness
	Watcher *application.Watcher
	UserOf  func(*http.Request) string
	LangOf  func(*http.Request) string
	Root    context.Context
}

type handler struct {
	deps Deps
}

func Register(mux *http.ServeMux, deps Deps) {
	if deps.UserOf == nil {
		deps.UserOf = func(*http.Request) string { return "" }
	}
	if deps.LangOf == nil {
		deps.LangOf = func(*http.Request) string { return "" }
	}
	if deps.Root == nil {
		deps.Root = context.Background()
	}
	h := handler{deps: deps}
	mux.HandleFunc("GET /api/companion", h.state)
	mux.HandleFunc("POST /api/companion/talk", h.talk)
}

func (h handler) state(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if h.deps.Harness == nil {
		writeJSON(w, http.StatusOK, StateDTO{Lines: []LineDTO{}})
		return
	}
	user := h.deps.UserOf(r)
	if r.URL.Query().Get("watch") == "1" {
		h.deps.Watcher.Seen(user, h.deps.LangOf(r))
	}
	writeJSON(w, http.StatusOK, toStateDTO(h.deps.Harness.Status(user)))
}

func (h handler) talk(w http.ResponseWriter, r *http.Request) {
	if h.deps.Harness == nil {
		writeError(w, http.StatusNotFound, codeOff)
		return
	}
	req, status, code := readTalk(w, r)
	if code != "" {
		writeError(w, status, code)
		return
	}
	ctx, cancel := h.turnContext(r.Context())
	defer cancel()
	deadline := time.Now().Add(turnTimeout + writeMargin)
	if err := http.NewResponseController(w).SetWriteDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
		log.Printf("companion write deadline: %v", err)
	}
	out := application.NewTalk(h.deps.Harness).Execute(ctx, application.TalkInput{User: h.deps.UserOf(r), Message: req.Message, Lang: h.deps.LangOf(r)})
	if out.Busy {
		writeError(w, http.StatusConflict, codeBusy)
		return
	}
	reply := toReplyDTO(out.Reply)
	reply.Question = out.Question
	writeJSON(w, http.StatusOK, reply)
}

func (h handler) turnContext(request context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(request), turnTimeout)
	stop := context.AfterFunc(h.deps.Root, cancel)
	return ctx, func() {
		stop()
		cancel()
	}
}

func readTalk(w http.ResponseWriter, r *http.Request) (TalkRequest, int, string) {
	var req TalkRequest
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != mediaJSON {
		return req, http.StatusUnsupportedMediaType, codeUnsupported
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return req, http.StatusRequestEntityTooLarge, codeTextTooLong
		}
		return req, http.StatusBadRequest, codeInvalidJSON
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return req, http.StatusBadRequest, codeInvalidJSON
	}
	if strings.TrimSpace(req.Message) == "" {
		return req, http.StatusBadRequest, codeEmptyText
	}
	if utf8.RuneCountInString(req.Message) > MaxMessageRunes {
		return req, http.StatusRequestEntityTooLarge, codeTextTooLong
	}
	return req, http.StatusOK, ""
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", mediaJSON)
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("companion response: %v", err)
	}
}

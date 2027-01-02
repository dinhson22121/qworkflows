package api

import (
	"context"
	"log"
	"net/http"

	"github.com/dinhson22121/qworkflows/internal/panes/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	routePane     = "GET /api/panes/{agentId}"
	routeMessages = "POST /api/panes/{agentId}/messages"
	routeKeys     = "POST /api/panes/{agentId}/keys"

	pathParamAgent = "agentId"
	headerCache    = "Cache-Control"
	cacheNoStore   = "no-store"
)

type ViewUseCase interface {
	Execute(ctx context.Context, sessionID string) (application.PaneView, error)
}

type SendUseCase interface {
	Execute(ctx context.Context, user, sessionID, text string) (application.PaneView, error)
}

type PressUseCase interface {
	Execute(ctx context.Context, user, sessionID, key, question string) (application.PaneView, error)
}

type Deps struct {
	View   ViewUseCase
	Send   SendUseCase
	Press  PressUseCase
	UserOf func(*http.Request) string
}

type handler struct {
	deps Deps
}

type userHandler func(w http.ResponseWriter, r *http.Request, user string)

func Register(mux *http.ServeMux, deps Deps) {
	h := handler{deps: deps}
	mux.HandleFunc(routePane, h.guard(h.view, false))
	mux.HandleFunc(routeMessages, h.guard(h.sendMessage, true))
	mux.HandleFunc(routeKeys, h.guard(h.pressKey, true))
}

func (h handler) guard(next userHandler, writes bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(headerCache, cacheNoStore)
		user := h.userOf(r)
		if user == "" {
			writeError(w, http.StatusUnauthorized, codeUnauthorized)
			return
		}
		if writes && web.AccessFrom(r.Context()).ViewOnly {
			writeError(w, http.StatusForbidden, codeWritingOff)
			return
		}
		next(w, r, user)
	}
}

func (h handler) userOf(r *http.Request) string {
	if h.deps.UserOf == nil {
		return ""
	}
	return h.deps.UserOf(r)
}

func (h handler) view(w http.ResponseWriter, r *http.Request, _ string) {
	view, err := h.deps.View.Execute(r.Context(), r.PathValue(pathParamAgent))
	if err != nil {
		writeUseCaseError(w, err)
		return
	}
	if web.AccessFrom(r.Context()).ViewOnly {
		view.Writable = false
	}
	writeJSON(w, http.StatusOK, paneOf(view))
}

func (h handler) sendMessage(w http.ResponseWriter, r *http.Request, user string) {
	var req messageRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	view, err := h.deps.Send.Execute(r.Context(), user, r.PathValue(pathParamAgent), req.Text)
	if err != nil {
		writeUseCaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, paneOf(view))
}

func (h handler) pressKey(w http.ResponseWriter, r *http.Request, user string) {
	var req keyRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	view, err := h.deps.Press.Execute(r.Context(), user, r.PathValue(pathParamAgent), req.Key, req.Question)
	if err != nil {
		writeUseCaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, paneOf(view))
}

func logFailure(what string, err error) {
	if err != nil {
		log.Printf("panes %s: %v", what, err)
	}
}

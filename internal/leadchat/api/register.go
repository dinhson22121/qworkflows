package api

import (
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	defaultHeartbeat     = 15 * time.Second
	defaultWriteDeadline = 30 * time.Second

	routeChatPage    = "GET /chat"
	routeListLeads   = "GET /api/leads"
	routeStartLead   = "POST /api/leads"
	routeAudit       = "GET /api/leads/audit"
	routeSendMessage = "POST /api/leads/{id}/messages"
	routeDecide      = "POST /api/leads/{id}/permissions/{requestId}"
	routeStop        = "POST /api/leads/{id}/stop"
	routeEvents      = "GET /api/leads/{id}/events"

	headerCacheControl = "Cache-Control"
	cacheNoStore       = "no-store"
)

type Deps struct {
	Start         StartUseCase
	Send          SendUseCase
	Decide        DecideUseCase
	Answer        AnswerUseCase
	Stop          StopUseCase
	List          ListUseCase
	Subscribe     SubscribeUseCase
	Audit         AuditUseCase
	Projects      ProjectsUseCase
	Agents        application.RecordedAgents
	Terminal      TerminalLister
	Redact        func(string) string
	UserOf        func(*http.Request) string
	Renderer      *web.Renderer
	Bundle        *i18n.Bundle
	Now           func() time.Time
	Heartbeat     time.Duration
	WriteDeadline time.Duration
}

type handler struct {
	deps Deps
}

type userHandler func(w http.ResponseWriter, r *http.Request, user string)

func Register(mux *http.ServeMux, deps Deps) {
	h := handler{deps: withDefaults(deps)}
	mux.HandleFunc(routeChatPage, h.guard(h.chatPage, false))
	mux.HandleFunc(routeListLeads, h.guard(h.listLeads, false))
	mux.HandleFunc(routeStartLead, h.guard(h.startLead, true))
	mux.HandleFunc(routeAudit, h.guard(h.auditLog, false))
	mux.HandleFunc(routeSendMessage, h.guard(h.sendMessage, true))
	mux.HandleFunc(routeDecide, h.guard(h.decide, true))
	mux.HandleFunc(routeStop, h.guard(h.stop, true))
	mux.HandleFunc(routeEvents, h.guard(h.events, false))
}

func withDefaults(deps Deps) Deps {
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.Redact == nil {
		deps.Redact = identity
	}
	if deps.Agents == nil {
		deps.Agents = noRecordedAgents{}
	}
	if deps.Heartbeat <= 0 {
		deps.Heartbeat = defaultHeartbeat
	}
	if deps.WriteDeadline <= 0 {
		deps.WriteDeadline = defaultWriteDeadline
	}
	return deps
}

func identity(s string) string {
	return s
}

func (h handler) guard(next userHandler, writes bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(headerCacheControl, cacheNoStore)
		user := h.userOf(r)
		if user == "" {
			writeError(w, http.StatusUnauthorized, codeUnauthorized)
			return
		}
		if writes && web.AccessFrom(r.Context()).ViewOnly {
			writeError(w, http.StatusForbidden, codeViewOnly)
			return
		}
		next(w, r, user)
	}
}

func (h handler) userOf(r *http.Request) string {
	if h.deps.UserOf == nil {
		return ""
	}
	user := h.deps.UserOf(r)
	if strings.TrimSpace(user) == "" {
		return ""
	}
	return user
}

func logFailure(what string, err error) {
	if err != nil {
		log.Printf("leadchat %s: %v", what, err)
	}
}

type noRecordedAgents struct{}

func (noRecordedAgents) Recent(time.Time) []application.RecordedAgent { return nil }

func (noRecordedAgents) Find(string, time.Time) (application.RecordedAgent, bool) {
	return application.RecordedAgent{}, false
}

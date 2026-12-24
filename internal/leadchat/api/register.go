package api

import (
	"html/template"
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
	Stop          StopUseCase
	List          ListUseCase
	Subscribe     SubscribeUseCase
	Audit         AuditUseCase
	Projects      ProjectsUseCase
	Agents        application.RecordedAgents
	Companion     CompanionCard
	Terminal      TerminalLister
	Redact        func(string) string
	UserOf        func(*http.Request) string
	Renderer      *web.Renderer
	Bundle        *i18n.Bundle
	Now           func() time.Time
	Heartbeat     time.Duration
	WriteDeadline time.Duration
}

// CompanionCard supplies the shared companion card for the context column.
type CompanionCard interface {
	Render(r *http.Request, page web.Page) (template.HTML, error)
}

type handler struct {
	deps Deps
}

type userHandler func(w http.ResponseWriter, r *http.Request, user string)

func Register(mux *http.ServeMux, deps Deps) {
	h := handler{deps: withDefaults(deps)}
	mux.HandleFunc(routeChatPage, h.guard(h.chatPage))
	mux.HandleFunc(routeListLeads, h.guard(h.listLeads))
	mux.HandleFunc(routeStartLead, h.guard(h.startLead))
	mux.HandleFunc(routeAudit, h.guard(h.auditLog))
	mux.HandleFunc(routeSendMessage, h.guard(h.sendMessage))
	mux.HandleFunc(routeDecide, h.guard(h.decide))
	mux.HandleFunc(routeStop, h.guard(h.stop))
	mux.HandleFunc(routeEvents, h.guard(h.events))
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

func (h handler) guard(next userHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(headerCacheControl, cacheNoStore)
		user := h.userOf(r)
		if user == "" {
			writeError(w, http.StatusUnauthorized, codeUnauthorized)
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

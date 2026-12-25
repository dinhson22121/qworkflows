package api

import (
	"net/http"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	defaultHeartbeat     = 15 * time.Second
	defaultWriteDeadline = 30 * time.Second

	routeAgentPage = "GET /agents/{id}"
	routeMessages  = "GET /api/agents/{id}/messages"
	routeEvents    = "GET /api/events"
)

type SequencedEvent = application.SequencedEvent

type EventSource interface {
	Subscribe(lastEventID int64) (replay []SequencedEvent, live <-chan SequencedEvent, cancel func())
}

type ListUseCase interface {
	Execute(now time.Time) []application.Summary
}

type GetUseCase interface {
	Execute(id string, query application.MessageQuery, now time.Time) (application.AgentDetail, bool)
}

type ReadingStatusProvider interface {
	Status() application.ReadingStatus
}

type Deps struct {
	Events        EventSource
	List          ListUseCase
	Get           GetUseCase
	Reading       ReadingStatusProvider
	Renderer      *web.Renderer
	Bundle        *i18n.Bundle
	Now           func() time.Time
	Heartbeat     time.Duration
	WriteDeadline time.Duration
}

type handler struct {
	deps    Deps
	streams *streamLimiter
}

func Register(mux *http.ServeMux, deps Deps) {
	h := handler{deps: withDefaults(deps), streams: newStreamLimiter()}
	mux.HandleFunc(routeAgentPage, h.agentPage)
	mux.HandleFunc(routeMessages, h.messages)
	mux.HandleFunc(routeEvents, h.events)
}

func withDefaults(deps Deps) Deps {
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.Heartbeat <= 0 {
		deps.Heartbeat = defaultHeartbeat
	}
	if deps.WriteDeadline <= 0 {
		deps.WriteDeadline = defaultWriteDeadline
	}
	return deps
}

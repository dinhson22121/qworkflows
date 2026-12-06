package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
)

const (
	queryAgent        = "agent"
	headerLastEventID = "Last-Event-ID"
)

type agentChangedJSON struct {
	AgentID     string `json:"agentId"`
	Status      string `json:"status"`
	Team        string `json:"team"`
	Model       string `json:"model"`
	ModelFamily string `json:"modelFamily"`
	TokensTotal int64  `json:"tokensTotal"`
	Epoch       int    `json:"epoch"`
}

type tokensJSON struct {
	AgentID string `json:"agentId"`
	Total   int64  `json:"total"`
}

type messageEventJSON struct {
	AgentID string      `json:"agentId"`
	Message messageJSON `json:"message"`
}

type messageSeqJSON struct {
	AgentID string `json:"agentId"`
	Seq     int64  `json:"seq"`
}

func (h handler) events(w http.ResponseWriter, r *http.Request) {
	filter := r.URL.Query().Get(queryAgent)
	if filter != "" && !isValidAgentID(filter) {
		http.Error(w, "invalid agent id", http.StatusBadRequest)
		return
	}
	replay, live, cancel := h.deps.Events.Subscribe(parseLastEventID(r.Header.Get(headerLastEventID)))
	defer cancel()

	sse := newSSEWriter(w, h.deps.WriteDeadline)
	if err := sse.start(); err != nil {
		return
	}
	if err := h.streamReplay(sse, replay, filter); err != nil {
		logStreamEnd(err)
		return
	}
	logStreamEnd(h.pump(r.Context(), sse, live, filter))
}

func parseLastEventID(raw string) int64 {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 0 {
		return 0
	}
	return id
}

func logStreamEnd(err error) {
	if err != nil {
		log.Printf("events stream ended: %v", err)
	}
}

func (h handler) streamReplay(sse sseWriter, replay []SequencedEvent, filter string) error {
	for _, ev := range replay {
		if err := h.send(sse, ev, filter); err != nil {
			return err
		}
	}
	return nil
}

func (h handler) pump(ctx context.Context, sse sseWriter, live <-chan SequencedEvent, filter string) error {
	ticker := time.NewTicker(h.deps.Heartbeat)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := sse.write(heartbeatFrame); err != nil {
				return err
			}
		case ev, open := <-live:
			if !open {
				return nil
			}
			if err := h.send(sse, ev, filter); err != nil {
				return err
			}
		}
	}
}

func (h handler) send(sse sseWriter, ev SequencedEvent, filter string) error {
	payload, ok := h.payloadFor(ev.Event, filter)
	if !ok {
		return nil
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode %s event: %w", ev.Event.Kind, err)
	}
	return sse.write(fmt.Sprintf("id: %d\nevent: %s\ndata: %s\n\n", ev.ID, ev.Event.Kind, data))
}

func (h handler) payloadFor(ev application.Event, filter string) (any, bool) {
	if filter != "" && ev.AgentID != filter {
		return nil, false
	}
	switch ev.Kind {
	case application.EventMessage:
		return messagePayload(ev, filter != "")
	case application.EventAgentChanged:
		return h.agentChangedPayload(ev.AgentID)
	case application.EventTokens:
		return h.tokensPayload(ev.AgentID)
	}
	return nil, false
}

func messagePayload(ev application.Event, scoped bool) (any, bool) {
	if ev.Message == nil {
		return nil, false
	}
	if !scoped {
		return messageSeqJSON{AgentID: ev.AgentID, Seq: ev.Message.Seq}, true
	}
	return messageEventJSON{AgentID: ev.AgentID, Message: messageDTO(*ev.Message)}, true
}

func (h handler) agentChangedPayload(id string) (any, bool) {
	s, ok := h.currentSummary(id)
	if !ok {
		return nil, false
	}
	return agentChangedJSON{
		AgentID:     s.ID,
		Status:      s.Status,
		Team:        s.Team,
		Model:       s.Model,
		ModelFamily: s.ModelFamily,
		TokensTotal: s.Tokens.Total(),
		Epoch:       s.Epoch,
	}, true
}

func (h handler) tokensPayload(id string) (any, bool) {
	s, ok := h.currentSummary(id)
	if !ok {
		return nil, false
	}
	return tokensJSON{AgentID: s.ID, Total: s.Tokens.Total()}, true
}

func (h handler) currentSummary(id string) (application.Summary, bool) {
	detail, found := h.deps.Get.Execute(id, summaryOnly, h.deps.Now())
	return detail.Summary, found
}

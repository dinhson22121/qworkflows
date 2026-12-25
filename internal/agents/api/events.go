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
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	queryAgent        = "agent"
	headerLastEventID = "Last-Event-ID"
)

type agentChangedJSON struct {
	AgentID     string `json:"agentId"`
	Status      string `json:"status"`
	Activity    string `json:"activity"`
	Model       string `json:"model"`
	ModelFamily string `json:"modelFamily"`
	TokensTotal int64  `json:"tokensTotal"`
	Epoch       int    `json:"epoch"`
}

type leadsChangedJSON struct{}

type readingProgressJSON struct {
	Active  bool `json:"active"`
	Percent int  `json:"percent"`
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
	userKey := streamOwner(r)
	if !h.streams.acquire(userKey) {
		http.Error(w, "too many event streams", http.StatusTooManyRequests)
		return
	}
	defer h.streams.release(userKey)
	replay, live, cancel := h.deps.Events.Subscribe(parseLastEventID(r.Header.Get(headerLastEventID)))
	defer cancel()

	sse := newSSEWriter(w, h.deps.WriteDeadline)
	if err := sse.start(); err != nil {
		return
	}
	if err := h.sendInitialReading(sse); err != nil {
		logStreamEnd(err)
		return
	}
	if err := streamReplay(sse, replay, filter); err != nil {
		logStreamEnd(err)
		return
	}
	logStreamEnd(h.pump(r.Context(), sse, live, filter))
}

func parseLastEventID(raw string) int64 {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 0 {
		return application.NoReplay
	}
	return id
}

func streamOwner(r *http.Request) string {
	account, _ := web.AccountFromContext(r.Context())
	return account.Email
}

func logStreamEnd(err error) {
	if err != nil {
		log.Printf("events stream ended: %v", err)
	}
}

func streamReplay(sse sseWriter, replay []SequencedEvent, filter string) error {
	for _, ev := range replay {
		if err := send(sse, ev, filter); err != nil {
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
			if err := send(sse, ev, filter); err != nil {
				return err
			}
		}
	}
}

func send(sse sseWriter, ev SequencedEvent, filter string) error {
	payload, ok := payloadFor(ev.Event, filter)
	if !ok {
		return nil
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode %s event: %w", ev.Event.Kind, err)
	}
	return sse.write(fmt.Sprintf("id: %d\nevent: %s\ndata: %s\n\n", ev.ID, ev.Event.Kind, data))
}

func (h handler) sendInitialReading(sse sseWriter) error {
	if h.deps.Reading == nil {
		return nil
	}
	st := h.deps.Reading.Status()
	if !st.Active {
		return nil
	}
	data, err := json.Marshal(readingProgressJSON{Active: st.Active, Percent: st.Percent})
	if err != nil {
		return fmt.Errorf("encode reading_progress event: %w", err)
	}
	return sse.write(fmt.Sprintf("event: %s\ndata: %s\n\n", application.EventReadingProgress, data))
}

func payloadFor(ev application.Event, filter string) (any, bool) {
	if ev.Kind == application.EventReadingProgress {
		return readingProgressPayload(ev.Reading)
	}
	if filter != "" && ev.AgentID != filter {
		return nil, false
	}
	switch ev.Kind {
	case application.EventMessage:
		return messagePayload(ev, filter != "")
	case application.EventAgentChanged:
		return agentChangedPayload(ev.Summary)
	case application.EventTokens:
		return tokensPayload(ev.Summary)
	case application.EventLeadsChanged:
		return leadsChangedJSON{}, filter == ""
	}
	return nil, false
}

func readingProgressPayload(s *application.ReadingStatus) (any, bool) {
	if s == nil {
		return nil, false
	}
	return readingProgressJSON{Active: s.Active, Percent: s.Percent}, true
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

func agentChangedPayload(s *application.Summary) (any, bool) {
	if s == nil {
		return nil, false
	}
	return agentChangedJSON{
		AgentID:     s.ID,
		Status:      s.Status,
		Activity:    s.Activity.Kind,
		Model:       s.Model,
		ModelFamily: s.ModelFamily,
		TokensTotal: s.Tokens.Total(),
		Epoch:       s.Epoch,
	}, true
}

func tokensPayload(s *application.Summary) (any, bool) {
	if s == nil {
		return nil, false
	}
	return tokensJSON{AgentID: s.ID, Total: s.Tokens.Total()}, true
}

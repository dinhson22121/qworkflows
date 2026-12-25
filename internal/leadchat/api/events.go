package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

const (
	queryAfter        = "after"
	headerLastEventID = "Last-Event-ID"
	eventNameChat     = "chat"
	eventNameInfo     = "info"
	eventNameEnd      = "end"
)

func (h handler) events(w http.ResponseWriter, r *http.Request, user string) {
	id, ok := leadIDFrom(r)
	if !ok {
		writeError(w, http.StatusBadRequest, codeInvalidID)
		return
	}
	sub, err := h.deps.Subscribe.Execute(user, id, resumeAfter(r))
	if err != nil {
		writeUseCaseError(w, err)
		return
	}
	if sub.Cancel != nil {
		defer sub.Cancel()
	}
	stream := newSSEWriter(w, h.deps.WriteDeadline)
	if err := stream.start(); err != nil {
		logFailure("stream start", err)
		return
	}
	logFailure("stream", h.stream(r.Context(), stream, sub))
}

func resumeAfter(r *http.Request) int64 {
	raw := r.Header.Get(headerLastEventID)
	if raw == "" {
		raw = r.URL.Query().Get(queryAfter)
	}
	return parseSeq(raw)
}

func (h handler) stream(ctx context.Context, sse sseWriter, sub application.Subscription) error {
	info, err := eventFrame("", eventNameInfo, streamInfoJSON{sessionDetailJSON: newSessionDetail(sub.Info), Missed: sub.Missed})
	if err != nil {
		return err
	}
	if err := sse.write(info); err != nil {
		return err
	}
	for _, ev := range sub.Replay {
		if err := h.writeChat(sse, ev); err != nil {
			return err
		}
	}
	if sub.Finished {
		return writeEnd(sse)
	}
	return h.pump(ctx, sse, sub.Live)
}

func writeEnd(sse sseWriter) error {
	frame, err := eventFrame("", eventNameEnd, struct{}{})
	if err != nil {
		return err
	}
	return sse.write(frame)
}

func (h handler) pump(ctx context.Context, sse sseWriter, live <-chan domain.ChatEvent) error {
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
			if ev.Kind == domain.EventEnd {
				return writeEnd(sse)
			}
			if err := h.writeChat(sse, ev); err != nil {
				return err
			}
		}
	}
}

func (h handler) writeChat(sse sseWriter, ev domain.ChatEvent) error {
	frame, err := h.chatFrame(ev)
	if err != nil {
		return err
	}
	return sse.write(frame)
}

func (h handler) chatFrame(ev domain.ChatEvent) (string, error) {
	payload := chatEventJSON{
		Seq:             ev.Seq,
		Kind:            string(ev.Kind),
		Text:            h.deps.Redact(ev.Text),
		ToolName:        ev.ToolName,
		ToolUseID:       ev.ToolUseID,
		RequestID:       ev.RequestID,
		Summary:         h.deps.Redact(ev.Summary),
		Detail:          ev.Detail,
		DetailTruncated: ev.DetailTruncated,
		Decision:        ev.Decision,
		IsError:         ev.IsError,
		State:           string(ev.State),
		Questions:       questionsJSON(ev.Questions),
	}
	return eventFrame(strconv.FormatInt(ev.Seq, 10), eventNameChat, payload)
}

func questionsJSON(questions []domain.Question) []questionJSON {
	out := make([]questionJSON, 0, len(questions))
	for _, q := range questions {
		options := make([]optionJSON, 0, len(q.Options))
		for _, o := range q.Options {
			options = append(options, optionJSON{Label: o.Label, Description: o.Description})
		}
		out = append(out, questionJSON{Question: q.Text, Header: q.Header, Options: options, MultiSelect: q.MultiSelect})
	}
	return out
}

package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	contentEventStream = "text/event-stream"
	heartbeatFrame     = ": hb\n\n"
)

type sseWriter struct {
	w        http.ResponseWriter
	rc       *http.ResponseController
	deadline time.Duration
}

func newSSEWriter(w http.ResponseWriter, deadline time.Duration) sseWriter {
	return sseWriter{w: w, rc: http.NewResponseController(w), deadline: deadline}
}

func (s sseWriter) start() error {
	h := s.w.Header()
	h.Set(headerContentType, contentEventStream)
	h.Set("X-Accel-Buffering", "no")
	s.w.WriteHeader(http.StatusOK)
	return s.flush()
}

func (s sseWriter) write(frame string) error {
	if err := s.rc.SetWriteDeadline(time.Now().Add(s.deadline)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	if _, err := io.WriteString(s.w, frame); err != nil {
		return err
	}
	return s.flush()
}

func (s sseWriter) flush() error {
	if err := s.rc.Flush(); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	return nil
}

func eventFrame(id, name string, payload any) (string, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("encode %s event: %w", name, err)
	}
	if id == "" {
		return fmt.Sprintf("event: %s\ndata: %s\n\n", name, data), nil
	}
	return fmt.Sprintf("id: %s\nevent: %s\ndata: %s\n\n", id, name, data), nil
}

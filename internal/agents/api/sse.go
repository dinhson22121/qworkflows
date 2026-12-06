package api

import (
	"errors"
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
	h.Set("Content-Type", contentEventStream)
	h.Set("Cache-Control", "no-cache")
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

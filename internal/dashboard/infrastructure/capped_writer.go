package infrastructure

import "bytes"

type cappedWriter struct {
	buffer    *bytes.Buffer
	remaining int
}

func (w *cappedWriter) Write(p []byte) (int, error) {
	if w.remaining > 0 {
		keep := min(len(p), w.remaining)
		w.buffer.Write(p[:keep])
		w.remaining -= keep
	}
	return len(p), nil
}

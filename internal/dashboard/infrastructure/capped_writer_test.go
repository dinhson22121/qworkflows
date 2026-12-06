package infrastructure

import (
	"bytes"
	"testing"
)

func TestCappedWriterKeepsOnlyRemainingBytesButReportsFullWrites(t *testing.T) {
	var buffer bytes.Buffer
	writer := &cappedWriter{buffer: &buffer, remaining: 5}

	written, err := writer.Write([]byte("abc"))
	if err != nil || written != 3 {
		t.Fatalf("first write = %d, %v", written, err)
	}
	written, err = writer.Write([]byte("defgh"))
	if err != nil || written != 5 {
		t.Fatalf("second write = %d, %v", written, err)
	}
	if _, err := writer.Write([]byte("ignored")); err != nil {
		t.Fatalf("third write error = %v", err)
	}

	if got := buffer.String(); got != "abcde" {
		t.Errorf("buffer = %q, want %q", got, "abcde")
	}
}

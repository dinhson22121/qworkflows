package infrastructure

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func appendFile(t *testing.T, path, content string) {
	t.Helper()
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer file.Close()
	if _, err := file.WriteString(content); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func writeTemp(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	appendFile(t, path, content)
	return path
}

func linesToStrings(lines [][]byte) []string {
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		out = append(out, string(line))
	}
	return out
}

func readTail(t *testing.T, tailer *Tailer, path string) ([][]byte, bool, error) {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var lines [][]byte
	var reset bool
	err = tailer.ReadBatches(path, file, defaultBatchBytes, func(batch [][]byte, batchReset, _ bool) {
		lines = append(lines, batch...)
		reset = reset || batchReset
	})
	return lines, reset, err
}

func mustRead(t *testing.T, tailer *Tailer, path string) ([]string, bool) {
	t.Helper()
	lines, reset, err := readTail(t, tailer, path)
	if err != nil {
		t.Fatalf("Read(%s) error = %v", path, err)
	}
	return linesToStrings(lines), reset
}

func assertLines(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("lines = %q, want %q", got, want)
	}
}

func TestTailerReadsIncrementalAppends(t *testing.T) {
	path := writeTemp(t, "session.jsonl", "one\n")
	tailer := NewTailer()
	lines, reset := mustRead(t, tailer, path)
	assertLines(t, lines, []string{"one"})
	if reset {
		t.Fatal("first read must not report reset")
	}

	appendFile(t, path, "two\nthree\n")
	lines, reset = mustRead(t, tailer, path)

	assertLines(t, lines, []string{"two", "three"})
	if reset {
		t.Fatal("append must not report reset")
	}
}

func TestTailerReturnsNothingWhenNoNewData(t *testing.T) {
	path := writeTemp(t, "session.jsonl", "one\n")
	tailer := NewTailer()
	mustRead(t, tailer, path)

	lines, reset := mustRead(t, tailer, path)

	assertLines(t, lines, nil)
	if reset {
		t.Fatal("unchanged file must not report reset")
	}
}

func TestTailerCompletesPartialLineOnLaterRead(t *testing.T) {
	path := writeTemp(t, "session.jsonl", "a\nb")
	tailer := NewTailer()
	lines, _ := mustRead(t, tailer, path)
	assertLines(t, lines, []string{"a"})

	appendFile(t, path, "c\n")
	lines, _ = mustRead(t, tailer, path)

	assertLines(t, lines, []string{"bc"})
}

func TestTailerResetsWhenFileTruncated(t *testing.T) {
	path := writeTemp(t, "session.jsonl", "first line of content\n")
	tailer := NewTailer()
	mustRead(t, tailer, path)
	if err := os.Truncate(path, 0); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	appendFile(t, path, "new\n")

	lines, reset := mustRead(t, tailer, path)

	assertLines(t, lines, []string{"new"})
	if !reset {
		t.Fatal("truncated file must report reset")
	}
}

func TestTailerResetsWhenFileRotated(t *testing.T) {
	path := writeTemp(t, "session.jsonl", "old\n")
	tailer := NewTailer()
	mustRead(t, tailer, path)
	if err := os.Rename(path, path+".1"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	appendFile(t, path, "fresh\n")

	lines, reset := mustRead(t, tailer, path)

	assertLines(t, lines, []string{"fresh"})
	if !reset {
		t.Fatal("rotated file must report reset")
	}
}

func TestTailerForgetMarksPathForResetOnNextRead(t *testing.T) {
	path := writeTemp(t, "session.jsonl", "one\n")
	tailer := NewTailer()
	mustRead(t, tailer, path)
	tailer.Forget(path)

	lines, reset := mustRead(t, tailer, path)

	assertLines(t, lines, []string{"one"})
	if !reset {
		t.Fatal("forgotten path must report reset on next read")
	}
	again, reset := mustRead(t, tailer, path)
	assertLines(t, again, nil)
	if reset {
		t.Fatal("reset flag must be consumed by the first read after forget")
	}
}

func TestTailerForgetOfUnknownPathDoesNotMarkReset(t *testing.T) {
	path := writeTemp(t, "session.jsonl", "one\n")
	tailer := NewTailer()
	tailer.Forget(path)

	lines, reset := mustRead(t, tailer, path)

	assertLines(t, lines, []string{"one"})
	if reset {
		t.Fatal("never-read path must not report reset")
	}
}

func openForSeek(t *testing.T, path string) *os.File {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	return file
}

func TestTailerSeekToEndSkipsExistingContent(t *testing.T) {
	path := writeTemp(t, "session.jsonl", "old\n")
	tailer := NewTailer()
	if err := tailer.SeekToEnd(path, openForSeek(t, path)); err != nil {
		t.Fatalf("SeekToEnd() error = %v", err)
	}

	lines, reset := mustRead(t, tailer, path)
	assertLines(t, lines, nil)
	if reset {
		t.Fatal("seek to end must not report reset")
	}

	appendFile(t, path, "new\n")
	lines, reset = mustRead(t, tailer, path)
	assertLines(t, lines, []string{"new"})
	if reset {
		t.Fatal("append after seek must not report reset")
	}
}

func TestTailerSeekToEndClearsPendingReset(t *testing.T) {
	path := writeTemp(t, "session.jsonl", "old\n")
	tailer := NewTailer()
	tailer.Forget(path)
	if err := tailer.SeekToEnd(path, openForSeek(t, path)); err != nil {
		t.Fatalf("SeekToEnd() error = %v", err)
	}

	lines, reset := mustRead(t, tailer, path)

	assertLines(t, lines, nil)
	if reset {
		t.Fatal("seek to end must drop the pending reset")
	}
}

func TestTailerSeekToEndUsesTheOpenedFileNotThePath(t *testing.T) {
	path := writeTemp(t, "session.jsonl", "x\n")
	opened := writeTemp(t, "opened.jsonl", "longer than the path\n")
	tailer := NewTailer()

	if err := tailer.SeekToEnd(path, openForSeek(t, opened)); err != nil {
		t.Fatalf("SeekToEnd() error = %v", err)
	}

	if got := tailer.states[path].offset; got != int64(len("longer than the path\n")) {
		t.Fatalf("offset = %d, want the size of the opened file", got)
	}
}

func TestTailerSkipsLineLongerThanLimitAndAdvances(t *testing.T) {
	long := strings.Repeat("x", maxLineBytes+1)
	path := writeTemp(t, "session.jsonl", long+"\nok\n")
	tailer := NewTailer()

	lines, _ := mustRead(t, tailer, path)

	assertLines(t, lines, []string{"ok"})
	again, _ := mustRead(t, tailer, path)
	assertLines(t, again, nil)
}

func TestTailerKeepsLineLargerThanReadBuffer(t *testing.T) {
	big := strings.Repeat("y", readBufferBytes*3)
	path := writeTemp(t, "session.jsonl", big+"\n")
	tailer := NewTailer()

	lines, _ := mustRead(t, tailer, path)

	assertLines(t, lines, []string{big})
}

func TestTailerSkipsUnterminatedLongLineUntilComplete(t *testing.T) {
	long := strings.Repeat("z", maxLineBytes+readBufferBytes)
	path := writeTemp(t, "session.jsonl", long)
	tailer := NewTailer()
	lines, _ := mustRead(t, tailer, path)
	assertLines(t, lines, nil)

	appendFile(t, path, "\nend\n")
	lines, _ = mustRead(t, tailer, path)

	assertLines(t, lines, []string{"end"})
}

func TestTailerTrimsCarriageReturnAndSkipsEmptyLines(t *testing.T) {
	path := writeTemp(t, "session.jsonl", "x\r\n\r\n\ny\r\n")
	tailer := NewTailer()

	lines, _ := mustRead(t, tailer, path)

	assertLines(t, lines, []string{"x", "y"})
}

func TestTailerReportsReadFailure(t *testing.T) {
	dir := t.TempDir()
	tailer := NewTailer()

	_, _, err := readTail(t, tailer, dir)

	if err == nil {
		t.Fatal("Read() on a directory must fail")
	}
}

type failingReader struct {
	*strings.Reader
	limit int64
}

func (r failingReader) Read(buf []byte) (int, error) {
	read := r.Size() - int64(r.Len())
	if read >= r.limit {
		return 0, errors.New("disk error")
	}
	return r.Reader.Read(buf[:min(int64(len(buf)), r.limit-read)])
}

func TestReadBatchesReportsOnlyDeliveredBytesAfterAReadError(t *testing.T) {
	file := failingReader{Reader: strings.NewReader("aaa\nbbb\nccc\nddd\n"), limit: 12}
	var delivered []string

	consumed, err := readBatches(file, 0, 3, func(lines [][]byte, more bool) {
		for _, line := range lines {
			delivered = append(delivered, string(line))
		}
	})

	if err == nil {
		t.Fatal("expected the read error")
	}
	if got := strings.Join(delivered, ","); got != "aaa,bbb" || consumed != int64(len("aaa\nbbb\n")) {
		t.Fatalf("delivered %q, consumed %d", got, consumed)
	}
}

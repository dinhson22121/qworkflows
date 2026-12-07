package infrastructure

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

type countingReaderAt struct {
	reader io.ReaderAt
	calls  int
	bytes  int64
}

func (c *countingReaderAt) ReadAt(p []byte, off int64) (int, error) {
	n, err := c.reader.ReadAt(p, off)
	c.calls++
	c.bytes += int64(n)
	return n, err
}

func writeAuditFixture(t *testing.T, count int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	users := []string{"alice", "bob", "ALICE"}
	var buf bytes.Buffer
	for i := 0; i < count; i++ {
		entry := entryAt(i)
		entry.User = users[i%len(users)]
		entry.Summary = strings.Repeat("s", (i*37)%113)
		line, err := json.Marshal(toRecord(entry))
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		buf.Write(line)
		buf.WriteByte(lineDelimiter)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return path
}

func referenceNewest(raw []byte, size, window int64, limit int, keep func(domain.AuditEntry) bool) ([]domain.AuditEntry, bool) {
	offset := max(0, size-window)
	data := raw[offset:size]
	truncated := offset > 0
	if truncated {
		idx := bytes.IndexByte(data, lineDelimiter)
		if idx < 0 {
			data = nil
		} else {
			data = data[idx+1:]
		}
	}
	lines := bytes.Split(data, []byte{lineDelimiter})
	out := []domain.AuditEntry{}
	for i := len(lines) - 1; i >= 0 && len(out) < limit; i-- {
		if entry, ok := decodeLine(lines[i]); ok && keep(entry) {
			out = append(out, entry)
		}
	}
	return out, truncated && len(out) < limit
}

func requestIDs(entries []domain.AuditEntry) string {
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		ids = append(ids, entry.RequestID)
	}
	return strings.Join(ids, ",")
}

func TestScanNewestMatchesWholeWindowReferenceAcrossChunkSizes(t *testing.T) {
	path := writeAuditFixture(t, 60)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	size := int64(len(raw))
	for _, chunk := range []int64{1, 7, 64, 333, auditChunkSize} {
		for _, window := range []int64{size, size / 2, 100, 1} {
			for _, user := range []string{"alice", "bob", "nobody"} {
				for _, limit := range []int{1, 5, 60, 500} {
					t.Run(fmt.Sprintf("chunk=%d window=%d user=%s limit=%d", chunk, window, user, limit), func(t *testing.T) {
						want, wantPartial := referenceNewest(raw, size, window, limit, ownedBy(user))

						got, truncated, err := scanNewest(path, size, window, chunk, limit, ownedBy(user))

						if err != nil {
							t.Fatalf("scanNewest: %v", err)
						}
						if requestIDs(got) != requestIDs(want) {
							t.Fatalf("entries = %s, want %s", requestIDs(got), requestIDs(want))
						}
						if gotPartial := truncated && len(got) < limit; gotPartial != wantPartial {
							t.Fatalf("partial = %v, want %v", gotPartial, wantPartial)
						}
					})
				}
			}
		}
	}
}

func TestRecentMatchesNewestFirstAcrossChunkSizes(t *testing.T) {
	path := writeAuditFixture(t, 40)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	want, _ := referenceNewest(raw, int64(len(raw)), auditReadWindow, 17, anyEntry)
	for _, chunk := range []int64{1, 7, auditChunkSize} {
		log := &FileAuditLog{path: path, chunkSize: chunk}

		got, err := log.Recent(17)

		if err != nil {
			t.Fatalf("chunk %d: Recent: %v", chunk, err)
		}
		if requestIDs(got) != requestIDs(want) {
			t.Fatalf("chunk %d: entries = %s, want %s", chunk, requestIDs(got), requestIDs(want))
		}
	}
}

func TestScanBackwardsStopsReadingOnceLimitIsMet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "big.jsonl")
	filler := strings.Repeat("z", 600)
	var buf bytes.Buffer
	for i := 0; i < 3000; i++ {
		entry := entryAt(i)
		entry.Summary = filler
		line, err := json.Marshal(toRecord(entry))
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		buf.Write(line)
		buf.WriteByte(lineDelimiter)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = f.Close() }()
	size := int64(buf.Len())
	counter := &countingReaderAt{reader: f}

	got, err := scanBackwards(counter, 0, size, auditChunkSize, 2, ownedBy("alice"))

	if err != nil {
		t.Fatalf("scanBackwards: %v", err)
	}
	if requestIDs(got) != "req-2999,req-2998" {
		t.Fatalf("entries = %s", requestIDs(got))
	}
	if counter.calls != 1 || counter.bytes != auditChunkSize {
		t.Fatalf("read %d calls / %d bytes, want one chunk of %d bytes", counter.calls, counter.bytes, auditChunkSize)
	}
}

func TestScanBackwardsReadsProgressivelyAsLimitGrows(t *testing.T) {
	path := writeAuditFixture(t, 400)
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = f.Close() }()
	size, err := fileSize(path)
	if err != nil {
		t.Fatalf("size: %v", err)
	}
	const chunk = 512
	counter := &countingReaderAt{reader: f}

	if _, err := scanBackwards(counter, 0, size, chunk, 3, anyEntry); err != nil {
		t.Fatalf("scanBackwards: %v", err)
	}

	if counter.bytes >= size || counter.calls > 3 {
		t.Fatalf("read %d bytes in %d calls of a %d byte file", counter.bytes, counter.calls, size)
	}
}

func TestRecentForPartialFlagAcrossChunkSizes(t *testing.T) {
	const tinyWindow = 1000
	tests := []struct {
		name        string
		window      int64
		limit       int
		wantPartial bool
	}{
		{"whole file scanned", auditScanWindow, 50, false},
		{"window cut but limit reached", tinyWindow, 1, false},
		{"window cut before limit", tinyWindow, 50, true},
	}
	for _, chunk := range []int64{7, auditChunkSize} {
		for _, tt := range tests {
			t.Run(fmt.Sprintf("chunk=%d %s", chunk, tt.name), func(t *testing.T) {
				log, _ := newTestAuditLog(t)
				for n := 0; n < 20; n++ {
					if err := log.Append(entryAt(n)); err != nil {
						t.Fatalf("Append: %v", err)
					}
				}
				log.scanWindow = tt.window
				log.chunkSize = chunk

				_, partial, err := log.RecentFor("alice", tt.limit)

				if err != nil || partial != tt.wantPartial {
					t.Fatalf("partial = %v err=%v, want %v", partial, err, tt.wantPartial)
				}
			})
		}
	}
}

func TestScanNewestReadsSingleUnterminatedLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "one.jsonl")
	line, err := json.Marshal(toRecord(entryAt(3)))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := os.WriteFile(path, line, 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	got, truncated, err := scanNewest(path, int64(len(line)), auditScanWindow, 5, 3, anyEntry)

	if err != nil || truncated || requestIDs(got) != "req-3" {
		t.Fatalf("got %s truncated=%v err=%v", requestIDs(got), truncated, err)
	}
}

func TestScanNewestReturnsErrorOnUnreadableSection(t *testing.T) {
	dir := t.TempDir()

	if _, _, err := scanNewest(dir, 64, auditScanWindow, 16, 1, anyEntry); err == nil {
		t.Fatal("expected error reading a directory section")
	}
}

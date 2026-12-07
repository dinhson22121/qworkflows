package infrastructure

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

const (
	auditDirPerm    = 0o700
	auditFilePerm   = 0o600
	auditReadWindow = 1 << 20
	auditScanWindow = 64 << 20
	auditChunkSize  = 64 << 10
	lineDelimiter   = '\n'
)

type FileAuditLog struct {
	mu            sync.Mutex
	path          string
	scanWindow    int64
	chunkSize     int64
	afterSnapshot func()
}

var _ application.AuditLog = (*FileAuditLog)(nil)

type auditRecord struct {
	At        string `json:"at"`
	User      string `json:"user"`
	SessionID string `json:"sessionId"`
	Project   string `json:"project"`
	RequestID string `json:"requestId"`
	Tool      string `json:"tool"`
	Summary   string `json:"summary"`
	Outcome   string `json:"outcome"`
	By        string `json:"by"`
	Result    string `json:"result"`
}

func NewFileAuditLog(path string) (*FileAuditLog, error) {
	if err := os.MkdirAll(filepath.Dir(path), auditDirPerm); err != nil {
		return nil, err
	}
	if err := touchFile(path); err != nil {
		return nil, err
	}
	if err := os.Chmod(path, auditFilePerm); err != nil {
		return nil, err
	}
	return &FileAuditLog{path: path, scanWindow: auditScanWindow, chunkSize: auditChunkSize}, nil
}

func (l *FileAuditLog) Append(entry domain.AuditEntry) error {
	line, err := json.Marshal(toRecord(entry))
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return appendLine(l.path, line)
}

func (l *FileAuditLog) Recent(limit int) ([]domain.AuditEntry, error) {
	if limit <= 0 {
		return []domain.AuditEntry{}, nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	size, err := fileSize(l.path)
	if err != nil {
		return nil, err
	}
	entries, _, err := scanNewest(l.path, size, auditReadWindow, l.chunk(), limit, anyEntry)
	return entries, err
}

func (l *FileAuditLog) RecentFor(user string, limit int) ([]domain.AuditEntry, bool, error) {
	if limit <= 0 {
		return []domain.AuditEntry{}, false, nil
	}
	size, err := l.snapshotSize()
	if err != nil {
		return nil, false, err
	}
	if l.afterSnapshot != nil {
		l.afterSnapshot()
	}
	entries, truncated, err := scanNewest(l.path, size, l.scanWindow, l.chunk(), limit, ownedBy(user))
	if err != nil {
		return nil, false, err
	}
	return entries, truncated && len(entries) < limit, nil
}

func (l *FileAuditLog) chunk() int64 {
	if l.chunkSize > 0 {
		return l.chunkSize
	}
	return auditChunkSize
}

func (l *FileAuditLog) snapshotSize() (int64, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return fileSize(l.path)
}

func fileSize(path string) (int64, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

func touchFile(path string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, auditFilePerm)
	if err != nil {
		return err
	}
	return f.Close()
}

func appendLine(path string, line []byte) (err error) {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_RDWR, auditFilePerm)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	payload, err := withLeadingDelimiterIfTorn(f, append(line, lineDelimiter))
	if err != nil {
		return err
	}
	if _, err = f.Write(payload); err != nil {
		return err
	}
	return f.Sync()
}

func withLeadingDelimiterIfTorn(f *os.File, payload []byte) ([]byte, error) {
	torn, err := endsWithTornLine(f)
	if err != nil || !torn {
		return payload, err
	}
	return append([]byte{lineDelimiter}, payload...), nil
}

func endsWithTornLine(f *os.File) (bool, error) {
	info, err := f.Stat()
	if err != nil || info.Size() == 0 {
		return false, err
	}
	last := make([]byte, 1)
	if _, err := f.ReadAt(last, info.Size()-1); err != nil {
		return false, err
	}
	return last[0] != lineDelimiter, nil
}

func scanNewest(path string, size, window, chunk int64, limit int, keep func(domain.AuditEntry) bool) ([]domain.AuditEntry, bool, error) {
	if size == 0 {
		return []domain.AuditEntry{}, false, nil
	}
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return []domain.AuditEntry{}, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = f.Close() }()
	offset := max(0, size-window)
	entries, err := scanBackwards(f, offset, size, chunk, limit, keep)
	if err != nil {
		return nil, false, err
	}
	return entries, offset > 0, nil
}

func scanBackwards(r io.ReaderAt, offset, end, chunk int64, limit int, keep func(domain.AuditEntry) bool) ([]domain.AuditEntry, error) {
	entries := make([]domain.AuditEntry, 0)
	var head []byte
	for pos := end; pos > offset && len(entries) < limit; {
		n := min(chunk, pos-offset)
		pos -= n
		piece, err := readSection(r, pos, n)
		if err != nil {
			return nil, err
		}
		segments := bytes.Split(append(piece, head...), []byte{lineDelimiter})
		head = segments[0]
		for i := len(segments) - 1; i > 0 && len(entries) < limit; i-- {
			entries = appendMatching(entries, segments[i], keep)
		}
	}
	if offset == 0 && len(entries) < limit {
		entries = appendMatching(entries, head, keep)
	}
	return entries, nil
}

func readSection(r io.ReaderAt, offset, n int64) ([]byte, error) {
	buf := make([]byte, n)
	read, err := r.ReadAt(buf, offset)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return buf[:read], nil
}

func appendMatching(entries []domain.AuditEntry, line []byte, keep func(domain.AuditEntry) bool) []domain.AuditEntry {
	entry, ok := decodeLine(line)
	if !ok || !keep(entry) {
		return entries
	}
	return append(entries, entry)
}

func anyEntry(domain.AuditEntry) bool {
	return true
}

func ownedBy(user string) func(domain.AuditEntry) bool {
	return func(entry domain.AuditEntry) bool {
		return strings.EqualFold(entry.User, user)
	}
}

func decodeLine(line []byte) (domain.AuditEntry, bool) {
	var rec auditRecord
	if len(line) == 0 || json.Unmarshal(line, &rec) != nil {
		return domain.AuditEntry{}, false
	}
	at, err := time.Parse(time.RFC3339, rec.At)
	if err != nil {
		return domain.AuditEntry{}, false
	}
	return fromRecord(rec, at), true
}

func toRecord(e domain.AuditEntry) auditRecord {
	return auditRecord{
		At:        e.At.UTC().Format(time.RFC3339),
		User:      e.User,
		SessionID: e.SessionID,
		Project:   e.Project,
		RequestID: e.RequestID,
		Tool:      e.Tool,
		Summary:   e.Summary,
		Outcome:   string(e.Outcome),
		By:        e.By,
		Result:    e.Result,
	}
}

func fromRecord(r auditRecord, at time.Time) domain.AuditEntry {
	return domain.AuditEntry{
		At:        at,
		User:      r.User,
		SessionID: r.SessionID,
		Project:   r.Project,
		RequestID: r.RequestID,
		Tool:      r.Tool,
		Summary:   r.Summary,
		Outcome:   domain.AuditOutcome(r.Outcome),
		By:        r.By,
		Result:    r.Result,
	}
}

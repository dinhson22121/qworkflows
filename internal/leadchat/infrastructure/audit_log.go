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
	lineDelimiter   = '\n'
)

type FileAuditLog struct {
	mu            sync.Mutex
	path          string
	scanWindow    int64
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
	return &FileAuditLog{path: path, scanWindow: auditScanWindow}, nil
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
	data, err := readTail(l.path, auditReadWindow)
	if err != nil {
		return nil, err
	}
	return decodeNewest(data, limit), nil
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
	data, truncated, err := readRange(l.path, size, l.scanWindow)
	if err != nil {
		return nil, false, err
	}
	entries := decodeNewestFor(data, user, limit)
	return entries, truncated && len(entries) < limit, nil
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

func readRange(path string, size, window int64) ([]byte, bool, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = f.Close() }()
	offset := max(0, size-window)
	data, err := io.ReadAll(io.NewSectionReader(f, offset, size-offset))
	if err != nil {
		return nil, false, err
	}
	if offset == 0 {
		return data, false, nil
	}
	return dropPartialHead(data), true, nil
}

func dropPartialHead(data []byte) []byte {
	idx := bytes.IndexByte(data, lineDelimiter)
	if idx < 0 {
		return nil
	}
	return data[idx+1:]
}

func readTail(path string, window int64) ([]byte, error) {
	size, err := fileSize(path)
	if err != nil {
		return nil, err
	}
	data, _, err := readRange(path, size, window)
	return data, err
}

func decodeNewest(data []byte, limit int) []domain.AuditEntry {
	lines := bytes.Split(data, []byte{lineDelimiter})
	out := make([]domain.AuditEntry, 0, min(limit, len(lines)))
	for i := len(lines) - 1; i >= 0 && len(out) < limit; i-- {
		if entry, ok := decodeLine(lines[i]); ok {
			out = append(out, entry)
		}
	}
	return out
}

func decodeNewestFor(data []byte, user string, limit int) []domain.AuditEntry {
	lines := bytes.Split(data, []byte{lineDelimiter})
	out := make([]domain.AuditEntry, 0, min(limit, len(lines)))
	for i := len(lines) - 1; i >= 0 && len(out) < limit; i-- {
		if entry, ok := decodeLine(lines[i]); ok && strings.EqualFold(entry.User, user) {
			out = append(out, entry)
		}
	}
	return out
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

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
	mu   sync.Mutex
	path string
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
	return &FileAuditLog{path: path}, nil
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

func (l *FileAuditLog) RecentFor(user string, limit int) ([]domain.AuditEntry, error) {
	if limit <= 0 {
		return []domain.AuditEntry{}, nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	data, err := readTail(l.path, auditScanWindow)
	if err != nil {
		return nil, err
	}
	return decodeNewestFor(data, user, limit), nil
}

func touchFile(path string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, auditFilePerm)
	if err != nil {
		return err
	}
	return f.Close()
}

func appendLine(path string, line []byte) (err error) {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, auditFilePerm)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	if _, err = f.Write(append(line, lineDelimiter)); err != nil {
		return err
	}
	return f.Sync()
}

func readTail(path string, window int64) ([]byte, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	offset := max(0, info.Size()-window)
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	if offset == 0 {
		return data, nil
	}
	if idx := bytes.IndexByte(data, lineDelimiter); idx >= 0 {
		return data[idx+1:], nil
	}
	return nil, nil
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

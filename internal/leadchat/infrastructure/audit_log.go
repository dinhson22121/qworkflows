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
	auditMaxBytes   = 64 << 20
	rotatedSuffix   = ".1"
	lineDelimiter   = '\n'
)

type FileAuditLog struct {
	mu            sync.Mutex
	path          string
	scanWindow    int64
	chunkSize     int64
	maxBytes      int64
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

type auditSource struct {
	file *os.File
	size int64
}

func NewFileAuditLog(path string) (*FileAuditLog, error) {
	if err := os.MkdirAll(filepath.Dir(path), auditDirPerm); err != nil {
		return nil, err
	}
	f, err := openAuditFile(path)
	if err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	return &FileAuditLog{path: path, scanWindow: auditScanWindow, chunkSize: auditChunkSize, maxBytes: auditMaxBytes}, nil
}

func (l *FileAuditLog) Append(entry domain.AuditEntry) error {
	line, err := json.Marshal(toRecord(entry))
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return appendLine(l.path, line, l.rotationLimit())
}

func (l *FileAuditLog) Recent(limit int) ([]domain.AuditEntry, error) {
	if limit <= 0 {
		return []domain.AuditEntry{}, nil
	}
	sources, err := l.snapshotSources()
	if err != nil {
		return nil, err
	}
	defer closeSources(sources)
	entries, _, err := scanSources(sources, auditReadWindow, l.chunk(), limit, anyEntry)
	return entries, err
}

func (l *FileAuditLog) RecentFor(user string, limit int) ([]domain.AuditEntry, bool, error) {
	if limit <= 0 {
		return []domain.AuditEntry{}, false, nil
	}
	sources, err := l.snapshotSources()
	if err != nil {
		return nil, false, err
	}
	defer closeSources(sources)
	if l.afterSnapshot != nil {
		l.afterSnapshot()
	}
	entries, truncated, err := scanSources(sources, l.scanWindow, l.chunk(), limit, ownedBy(user))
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

func (l *FileAuditLog) rotationLimit() int64 {
	if l.maxBytes > 0 {
		return l.maxBytes
	}
	return auditMaxBytes
}

func (l *FileAuditLog) snapshotSources() ([]auditSource, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var sources []auditSource
	for _, path := range []string{l.path, rotatedPath(l.path)} {
		src, found, err := openSource(path)
		if err != nil {
			closeSources(sources)
			return nil, err
		}
		if found {
			sources = append(sources, src)
		}
	}
	return sources, nil
}

func openSource(path string) (auditSource, bool, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return auditSource{}, false, nil
	}
	if err != nil {
		return auditSource{}, false, err
	}
	info, err := f.Stat()
	if err != nil {
		return auditSource{}, false, errors.Join(err, f.Close())
	}
	return auditSource{file: f, size: info.Size()}, true, nil
}

func closeSources(sources []auditSource) {
	for _, src := range sources {
		_ = src.file.Close()
	}
}

func rotatedPath(path string) string {
	return path + rotatedSuffix
}

func openAuditFile(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_RDWR|auditNoFollow, auditFilePerm)
	if err != nil {
		return nil, err
	}
	if err := f.Chmod(auditFilePerm); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return f, nil
}

func appendLine(path string, line []byte, limit int64) (err error) {
	payload := append(line, lineDelimiter)
	if err := rotateIfFull(path, int64(len(payload)), limit); err != nil {
		return err
	}
	f, err := openAuditFile(path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	payload, err = withLeadingDelimiterIfTorn(f, payload)
	if err != nil {
		return err
	}
	if _, err = f.Write(payload); err != nil {
		return err
	}
	return f.Sync()
}

func rotateIfFull(path string, incoming, limit int64) error {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size()+incoming <= limit {
		return nil
	}
	if err := os.Rename(path, rotatedPath(path)); err != nil {
		return err
	}
	return os.Chmod(rotatedPath(path), auditFilePerm)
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

func scanSources(sources []auditSource, window, chunk int64, limit int, keep func(domain.AuditEntry) bool) ([]domain.AuditEntry, bool, error) {
	entries := []domain.AuditEntry{}
	truncated := false
	for _, src := range sources {
		remaining := limit - len(entries)
		if remaining <= 0 {
			break
		}
		found, cut, err := scanNewestFrom(src.file, src.size, window, chunk, remaining, keep)
		if err != nil {
			return nil, false, err
		}
		entries = append(entries, found...)
		truncated = truncated || cut
	}
	return entries, truncated, nil
}

func scanNewestFrom(r io.ReaderAt, size, window, chunk int64, limit int, keep func(domain.AuditEntry) bool) ([]domain.AuditEntry, bool, error) {
	if size == 0 {
		return []domain.AuditEntry{}, false, nil
	}
	offset := max(0, size-window)
	entries, err := scanBackwards(r, offset, size, chunk, limit, keep)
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

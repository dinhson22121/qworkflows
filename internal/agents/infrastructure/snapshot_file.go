package infrastructure

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

const (
	DefaultSnapshotMaxBytes = 32 << 20
	snapshotHashBytes       = 4096
)

var _ application.SnapshotStore = (*FileSnapshotStore)(nil)

type FileSnapshotStore struct {
	Path     string
	MaxBytes int
	Logf     func(format string, args ...any)
}

func (s *FileSnapshotStore) Load() (application.Snapshot, bool) {
	if s.Path == "" {
		return application.Snapshot{}, false
	}
	raw, err := os.ReadFile(s.Path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			s.logf("ignoring unreadable snapshot %s: %v", s.Path, err)
		}
		return application.Snapshot{}, false
	}
	var snap application.Snapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		s.logf("ignoring damaged snapshot %s: %v", s.Path, err)
		return application.Snapshot{}, false
	}
	if snap.StateVersion != application.SnapshotStateVersion || snap.FilterVersion != domain.RedactVersion {
		s.logf("ignoring outdated snapshot %s (state=%d filter=%d)", s.Path, snap.StateVersion, snap.FilterVersion)
		return application.Snapshot{}, false
	}
	return snap, true
}

func (s *FileSnapshotStore) Save(snap application.Snapshot) error {
	if s.Path == "" {
		return nil
	}
	snap.StateVersion = application.SnapshotStateVersion
	snap.FilterVersion = domain.RedactVersion
	raw, err := marshalBoundedSnapshot(snap, s.maxBytes())
	if err != nil {
		return err
	}
	return writeFileAtomic(s.Path, raw, 0o600)
}

func (s *FileSnapshotStore) maxBytes() int {
	if s.MaxBytes > 0 {
		return s.MaxBytes
	}
	return DefaultSnapshotMaxBytes
}

func (s *FileSnapshotStore) logf(format string, args ...any) {
	if s.Logf != nil {
		s.Logf(format, args...)
		return
	}
	log.Printf(format, args...)
}

func marshalBoundedSnapshot(snap application.Snapshot, limit int) ([]byte, error) {
	raw, err := json.Marshal(snap)
	if err != nil || len(raw) <= limit || len(snap.Files) == 0 {
		return raw, err
	}
	ordered := oldestFileKeys(snap.Files)
	trimmed := application.Snapshot{
		StateVersion:  snap.StateVersion,
		FilterVersion: snap.FilterVersion,
		Files:         make(map[string]application.FileSnapshot, len(snap.Files)),
	}
	for k, v := range snap.Files {
		trimmed.Files[k] = v
	}
	for _, key := range ordered {
		delete(trimmed.Files, key)
		raw, err = json.Marshal(trimmed)
		if err != nil || len(raw) <= limit {
			return raw, err
		}
	}
	return raw, nil
}

func oldestFileKeys(files map[string]application.FileSnapshot) []string {
	keys := make([]string, 0, len(files))
	for k := range files {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b string) int {
		if cmp := files[a].Agent.LastActivity.Compare(files[b].Agent.LastActivity); cmp != 0 {
			return cmp
		}
		if a < b {
			return -1
		}
		if a > b {
			return 1
		}
		return 0
	})
	return keys
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create snapshot dir: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".agents-snapshot-*.tmp")
	if err != nil {
		return fmt.Errorf("create snapshot temp file: %w", err)
	}
	tmpPath := tmp.Name()
	if err := writeAndSync(tmp, data, perm); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("rename snapshot: %w", err)
	}
	return nil
}

func writeAndSync(file *os.File, data []byte, perm os.FileMode) error {
	if err := file.Chmod(perm); err != nil {
		_ = file.Close()
		return err
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

func HashFileRange(file *os.File, offset int64) (string, string, error) {
	headLen := min(offset, snapshotHashBytes)
	headHash, err := hashSlice(file, 0, headLen)
	if err != nil {
		return "", "", err
	}
	tailStart := max(offset-snapshotHashBytes, 0)
	tailHash, err := hashSlice(file, tailStart, offset-tailStart)
	if err != nil {
		return "", "", err
	}
	return headHash, tailHash, nil
}

func hashSlice(file *os.File, start, length int64) (string, error) {
	if length <= 0 {
		sum := sha256.Sum256(nil)
		return hex.EncodeToString(sum[:]), nil
	}
	buf := make([]byte, length)
	n, err := file.ReadAt(buf, start)
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	sum := sha256.Sum256(buf[:n])
	return hex.EncodeToString(sum[:]), nil
}

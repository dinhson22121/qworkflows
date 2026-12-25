package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/dinhson22121/qworkflows/internal/companion/domain"
)

const (
	notesDirPerm  os.FileMode = 0o700
	notesFilePerm os.FileMode = 0o600
	maxNotesBytes             = domain.MaxNotesRunes * 4
)

type FileNotesStore struct {
	path string
}

func NewFileNotesStore(path string) *FileNotesStore {
	return &FileNotesStore{path: path}
}

func (s *FileNotesStore) Load(ctx context.Context) (domain.Notes, error) {
	if err := ctx.Err(); err != nil {
		return domain.Notes{}, err
	}
	info, err := os.Lstat(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return domain.Notes{}, nil
	}
	if err != nil {
		return domain.Notes{}, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return domain.Notes{}, fmt.Errorf("notes path must be a regular file")
	}
	if info.Size() > maxNotesBytes {
		return domain.Notes{}, fmt.Errorf("notes file exceeds maximum size")
	}
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return domain.Notes{}, err
	}
	return domain.NewNotes(string(raw), info.ModTime()), nil
}

func (s *FileNotesStore) Save(ctx context.Context, notes domain.Notes) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	clean := domain.NewNotes(notes.Text, time.Now())
	return writePrivate(s.path, []byte(clean.Text))
}

func writePrivate(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, notesDirPerm); err != nil {
		return err
	}
	if err := rejectSymlink(path); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".companion-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if err := writeTempFile(tmp, tmpPath, data); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return os.Rename(tmpPath, path)
}

func rejectSymlink(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return fmt.Errorf("refusing to write a non-regular companion file")
	}
	return nil
}

func writeTempFile(tmp *os.File, tmpPath string, data []byte) error {
	if err := os.Chmod(tmpPath, notesFilePerm); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	return tmp.Close()
}

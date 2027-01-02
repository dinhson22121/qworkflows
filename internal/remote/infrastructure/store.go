package infrastructure

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/dinhson22121/qworkflows/internal/remote/domain"
)

const (
	dirMode         = 0o700
	fileMode        = 0o600
	groupOtherBits  = 0o077
	stateFileName   = "state.json"
	tempFilePattern = ".tmp-*"
)

var ErrStoreDamaged = errors.New("remote store is damaged")

type Store struct {
	dir string
}

func OpenStore(dir string) (*Store, error) {
	if !filepath.IsAbs(dir) {
		return nil, fmt.Errorf("remote directory must be an absolute path: %s", dir)
	}
	info, err := os.Lstat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if err := os.MkdirAll(dir, dirMode); err != nil {
			return nil, err
		}
		if err := os.Chmod(dir, dirMode); err != nil {
			return nil, err
		}
		return &Store{dir: dir}, nil
	case err != nil:
		return nil, err
	}
	if reason := privateProblem(info, true); reason != "" {
		return nil, fmt.Errorf("remote directory %s refused: %s", dir, reason)
	}
	return &Store{dir: dir}, nil
}

func privateProblem(info fs.FileInfo, isDir bool) string {
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		return "it is a symbolic link"
	case isDir && !info.IsDir():
		return "it is not a directory"
	case !isDir && !info.Mode().IsRegular():
		return "it is not a regular file"
	case !isOwnedByCurrentUser(info):
		return "it belongs to another user"
	case info.Mode().Perm()&groupOtherBits != 0:
		return "group or other users can access it"
	}
	return ""
}

func isOwnedByCurrentUser(info fs.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Getuid()
}

func (s *Store) Read(name string) ([]byte, error) {
	path := filepath.Join(s.dir, name)
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if reason := privateProblem(info, false); reason != "" {
		return nil, fmt.Errorf("%s refused: %s: %w", path, reason, ErrStoreDamaged)
	}
	return os.ReadFile(path)
}

func (s *Store) Write(name string, data []byte) error {
	temp, err := os.CreateTemp(s.dir, name+tempFilePattern)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(temp.Name()) }()
	if err := temp.Chmod(fileMode); err != nil {
		_ = temp.Close()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), filepath.Join(s.dir, name))
}

func (s *Store) LoadState() (domain.State, error) {
	data, err := s.Read(stateFileName)
	if errors.Is(err, fs.ErrNotExist) {
		return domain.State{}, nil
	}
	if err != nil {
		return domain.State{}, err
	}
	var state domain.State
	if err := json.Unmarshal(data, &state); err != nil {
		return domain.State{}, fmt.Errorf("%w: %w", ErrStoreDamaged, err)
	}
	return state, nil
}

func (s *Store) SaveState(state domain.State) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return s.Write(stateFileName, data)
}

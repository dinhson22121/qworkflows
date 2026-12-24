package infrastructure

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

var errNotRegularFile = errors.New("not a regular file")

// openInside checks the opened file itself, because a sandbox can swap the path at any moment.
// O_NONBLOCK keeps a named pipe from blocking the open.
func openInside(root, path string) (*os.File, error) {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return nil, fmt.Errorf("resolve sandbox path: %w", err)
	}
	folder, err := os.OpenRoot(root)
	if err != nil {
		return nil, fmt.Errorf("open sandbox folder: %w", err)
	}
	defer folder.Close()
	file, err := folder.OpenFile(rel, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("open sandbox file: %w", err)
	}
	return requireRegular(file)
}

func openRegularFile(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	return requireRegular(file)
}

func requireRegular(file *os.File) (*os.File, error) {
	info, err := file.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = errNotRegularFile
	}
	if err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

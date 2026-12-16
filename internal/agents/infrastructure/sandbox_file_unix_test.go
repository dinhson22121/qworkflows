//go:build unix

package infrastructure

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestOpenInsideReadsOnlyRegularFilesOfTheSandbox(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "host.jsonl")
	writeFixture(t, outside, lineHost)
	root := t.TempDir()
	path := func(name string) string { return filepath.Join(root, name) }
	writeFixture(t, path("ok"), lineOne)
	if err := errors.Join(os.Symlink(outside, path("link")), os.Symlink(filepath.Dir(outside), path("dir")), syscall.Mkfifo(path("pipe"), 0o600)); err != nil {
		t.Fatal(err)
	}

	file, err := openInside(root, path("ok"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if data, err := io.ReadAll(file); err != nil || string(data) != lineOne {
		t.Errorf("content = %q, %v", data, err)
	}
	for _, name := range []string{"link", "dir/host.jsonl", "pipe", ".", "../x"} {
		if file, err := openInside(root, path(name)); err == nil {
			file.Close()
			t.Errorf("openInside(%q) error = nil", name)
		}
	}
	if _, err := openInside(root, path("missing")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing file error = %v", err)
	}
}

package infrastructure

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/remote/domain"
)

func TestOpenStoreCreatesPrivateDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "remote")

	if _, err := OpenStore(dir); err != nil {
		t.Fatalf("OpenStore() error = %v", err)
	}

	info, err := os.Stat(dir)
	if err != nil || info.Mode().Perm() != dirMode {
		t.Fatalf("mode = %v err=%v", info.Mode().Perm(), err)
	}
}

func TestOpenStoreRefusesRelativePath(t *testing.T) {
	if _, err := OpenStore("remote"); err == nil {
		t.Fatal("relative directory accepted")
	}
}

func TestOpenStoreRefusesFileInPlaceOfDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "remote")
	if err := os.WriteFile(path, []byte("x"), fileMode); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	if _, err := OpenStore(path); err == nil {
		t.Fatal("file accepted as the remote directory")
	}
}

func TestLoadStateReturnsEmptyWhenNothingSaved(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "remote"))
	if err != nil {
		t.Fatalf("OpenStore() error = %v", err)
	}

	state, err := store.LoadState()

	if err != nil || state.Host != "" || len(state.Devices) != 0 {
		t.Fatalf("LoadState() = %+v, %v", state, err)
	}
}

func TestLoadStateRejectsDamagedJSON(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "remote"))
	if err != nil {
		t.Fatalf("OpenStore() error = %v", err)
	}
	if err := store.Write(stateFileName, []byte("{not json")); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	_, err = store.LoadState()

	if !errors.Is(err, ErrStoreDamaged) {
		t.Fatalf("LoadState() error = %v", err)
	}
}

func TestSaveAndLoadStateRoundTrip(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "remote"))
	if err != nil {
		t.Fatalf("OpenStore() error = %v", err)
	}
	want := domain.State{Host: "home.example.net", Blocked: true, Devices: []domain.Device{{ID: "a1", Name: "PC", Access: domain.AccessView}}}
	if err := store.SaveState(want); err != nil {
		t.Fatalf("SaveState() error = %v", err)
	}

	got, err := store.LoadState()

	if err != nil || got.Host != want.Host || !got.Blocked || len(got.Devices) != 1 || got.Devices[0].Name != "PC" {
		t.Fatalf("LoadState() = %+v, %v", got, err)
	}
}

func TestWriteFailsWhenDirectoryIsGone(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "remote"))
	if err != nil {
		t.Fatalf("OpenStore() error = %v", err)
	}
	if err := os.RemoveAll(store.dir); err != nil {
		t.Fatalf("RemoveAll() error = %v", err)
	}

	if err := store.Write("x.json", []byte("{}")); err == nil {
		t.Fatal("Write() succeeded without a directory")
	}
}

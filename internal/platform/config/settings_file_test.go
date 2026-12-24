package config

import (
	"os"
	"path/filepath"
	"testing"
)

func loadTestEnv(path string) (map[string]string, error) {
	settings, err := openSettings(path, homeRule)
	return settings.Values, err
}

func writeHomeEnv(t *testing.T, mode os.FileMode) (home, target string) {
	t.Helper()
	home = t.TempDir()
	target = HomeEnvFile(home)
	if err := os.MkdirAll(filepath.Dir(target), privateDirMode); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("QW_ADDR=127.0.0.1:8090\n"), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(target, mode); err != nil {
		t.Fatal(err)
	}
	return home, target
}

func TestLoadSettingsFollowsHomeSymlinkToPrivateFile(t *testing.T) {
	elsewhere := t.TempDir()
	target := filepath.Join(elsewhere, "dotenv")
	if err := os.WriteFile(target, []byte("QW_ADDR=127.0.0.1:8099\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(HomeEnvFile(home)), privateDirMode); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, HomeEnvFile(home)); err != nil {
		t.Fatal(err)
	}

	settings, err := LoadSettings(t.TempDir(), home)

	if err != nil || settings.Values["QW_ADDR"] != "127.0.0.1:8099" {
		t.Fatalf("settings = %+v, err = %v", settings, err)
	}
}

func TestLoadSettingsRefusesHomeSymlinkToFileWritableByOthers(t *testing.T) {
	elsewhere := t.TempDir()
	target := filepath.Join(elsewhere, "dotenv")
	if err := os.WriteFile(target, nil, 0o646); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(target, 0o646); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(HomeEnvFile(home)), privateDirMode); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, HomeEnvFile(home)); err != nil {
		t.Fatal(err)
	}

	if _, err := LoadSettings(t.TempDir(), home); err == nil {
		t.Fatal("want an error for a target that others can write")
	}
}

func TestLoadSettingsRefusesHomeEnvThatIsAFolder(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(HomeEnvFile(home), privateDirMode); err != nil {
		t.Fatal(err)
	}

	if _, err := LoadSettings(t.TempDir(), home); err == nil {
		t.Fatal("want an error for a folder")
	}
}

func TestLoadSettingsReportsHomeFileReadableByOthers(t *testing.T) {
	home, _ := writeHomeEnv(t, 0o644)

	settings, err := LoadSettings(t.TempDir(), home)

	if err != nil || !settings.ReadableByOthers || settings.Values["QW_ADDR"] != "127.0.0.1:8090" {
		t.Fatalf("settings = %+v, err = %v", settings, err)
	}
}

func TestLoadSettingsHomeFileWithPrivateModeIsNotReportedReadable(t *testing.T) {
	home, _ := writeHomeEnv(t, 0o600)

	settings, err := LoadSettings(t.TempDir(), home)

	if err != nil || settings.ReadableByOthers {
		t.Fatalf("settings = %+v, err = %v", settings, err)
	}
}

func TestLoadSettingsRefusesLocalSymlinkEvenWhenTargetIsPrivate(t *testing.T) {
	work, elsewhere := t.TempDir(), t.TempDir()
	target := writeLocalEnv(t, elsewhere, 0o600)
	if err := os.Symlink(target, filepath.Join(work, ".env")); err != nil {
		t.Fatal(err)
	}

	if _, err := LoadSettings(work, t.TempDir()); err == nil {
		t.Fatal("want an error for a local symbolic link")
	}
}

func TestLoadSettingsMissingFilesAreEmpty(t *testing.T) {
	settings, err := LoadSettings(t.TempDir(), t.TempDir())

	if err != nil || settings.Values == nil || len(settings.Values) != 0 {
		t.Fatalf("settings = %+v, err = %v", settings, err)
	}
}

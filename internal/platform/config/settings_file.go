package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

const otherWriteBits = 0o002

type Settings struct {
	Path             string
	Values           map[string]string
	ReadableByOthers bool
}

type settingsRule struct {
	refuseLink bool
	problem    func(fs.FileInfo) string
	hint       func(path string) string
}

var (
	privateRule = settingsRule{refuseLink: true, problem: privateFileProblem, hint: chmodHint}
	homeRule    = settingsRule{problem: homeFileProblem, hint: homeHint}
)

func LoadSettings(workDir, homeDir string) (Settings, error) {
	local := filepath.Join(workDir, localEnvFile)
	_, err := os.Lstat(local)
	switch {
	case err == nil:
		return openSettings(local, privateRule)
	case errors.Is(err, fs.ErrNotExist):
		return openSettings(HomeEnvFile(homeDir), homeRule)
	default:
		return Settings{}, err
	}
}

func openSettings(path string, rule settingsRule) (Settings, error) {
	flags := os.O_RDONLY
	if rule.refuseLink {
		flags |= syscall.O_NOFOLLOW
	}
	f, err := os.OpenFile(path, flags, 0)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Settings{Path: path, Values: map[string]string{}}, nil
	case errors.Is(err, syscall.ELOOP):
		return Settings{}, refused(path, "it is a symbolic link", rule)
	case err != nil:
		return Settings{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Settings{}, err
	}
	if reason := rule.problem(info); reason != "" {
		return Settings{}, refused(path, reason, rule)
	}
	values, err := parseDotEnv(f)
	if err != nil {
		return Settings{}, err
	}
	return Settings{
		Path:             path,
		Values:           values,
		ReadableByOthers: info.Mode().Perm()&groupAndOtherReadBits != 0,
	}, nil
}

func refused(path, reason string, rule settingsRule) error {
	return fmt.Errorf("settings file %s refused: %s. %s", path, reason, rule.hint(path))
}

func chmodHint(path string) string {
	return fmt.Sprintf("If it is your own file, run `chmod 600 %s`; otherwise start qworkflows from another folder", path)
}

func homeHint(string) string {
	return "Make the file, or the file the link points to, private to your user (no write access for other users)."
}

func homeFileProblem(info fs.FileInfo) string {
	switch {
	case !info.Mode().IsRegular():
		return "it is not a regular file"
	case !isOwnedByCurrentUser(info):
		return "it belongs to another user"
	case info.Mode().Perm()&otherWriteBits != 0:
		return "other users can write it"
	}
	return ""
}

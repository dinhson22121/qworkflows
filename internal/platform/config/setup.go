package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

const (
	localEnvFile          = ".env"
	homeFolder            = ".qworkflows"
	homeEnvFile           = "env"
	privateDirMode        = 0o700
	privateFileMode       = 0o600
	groupAndOtherBits     = 0o077
	groupAndOtherReadBits = 0o044
	refusedEnvFileFormat  = "settings file %s refused: %s. If it is your own file, run `chmod 600 %s`; otherwise start qworkflows from another folder"
	envFileStructure      = `QW_ADDR=%s
QW_BASE_URL=http://%s
QW_ALLOWED_EMAILS=
GOOGLE_CLIENT_ID=
GOOGLE_CLIENT_SECRET=
QW_SESSION_SECRET=%s
QW_LEAD_PROJECTS=
QW_HISTORY_DAYS=30
QW_REVOCATIONS_FILE=%s
QW_AUDIT_LOG=%s
`
)

var ErrEnvFileExists = errors.New("the settings file already exists")

func HomeEnvFile(homeDir string) string {
	return filepath.Join(homeDir, homeFolder, homeEnvFile)
}

func FindEnvFile(workDir, homeDir string) (string, error) {
	local := filepath.Join(workDir, localEnvFile)
	info, err := os.Lstat(local)
	if errors.Is(err, fs.ErrNotExist) {
		return HomeEnvFile(homeDir), nil
	}
	if err != nil {
		return "", err
	}
	if reason := privateFileProblem(info); reason != "" {
		return "", fmt.Errorf(refusedEnvFileFormat, local, reason, local)
	}
	return local, nil
}

func privateFileProblem(info fs.FileInfo) string {
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		return "it is a symbolic link"
	case !info.Mode().IsRegular():
		return "it is not a regular file"
	case !isOwnedByCurrentUser(info):
		return "it belongs to another user"
	case info.Mode().Perm()&groupAndOtherBits != 0:
		return "group or other users can access it"
	}
	return ""
}

func isOwnedByCurrentUser(info fs.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Getuid()
}

func ReadableByOthers(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().Perm()&groupAndOtherReadBits != 0
}

func WriteEnvFile(homeDir string) (string, error) {
	path := HomeEnvFile(homeDir)
	secret, err := newSessionSecret()
	if err != nil {
		return "", err
	}
	folder := filepath.Dir(path)
	if err := os.MkdirAll(folder, privateDirMode); err != nil {
		return "", err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, privateFileMode)
	if errors.Is(err, fs.ErrExist) {
		return path, fmt.Errorf("%w: %s", ErrEnvFileExists, path)
	}
	if err != nil {
		return "", err
	}
	data := filepath.Join(folder, "data")
	_, writeErr := fmt.Fprintf(file, envFileStructure, defaultAddr, defaultAddr, secret,
		strconv.Quote(filepath.Join(data, "session-revocations.jsonl")),
		strconv.Quote(filepath.Join(data, "leadchat-audit.jsonl")))
	return path, errors.Join(writeErr, file.Close())
}

func newSessionSecret() (string, error) {
	raw := make([]byte, minSessionSecretBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}

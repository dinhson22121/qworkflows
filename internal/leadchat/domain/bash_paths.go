package domain

import (
	"os"
	"path/filepath"
	"strings"
)

func bashPathReason(arg, projectDir string, mustBeFile bool) string {
	if strings.HasPrefix(arg, "/") || strings.Contains(arg, parentSegment) {
		return reasonBashAsk
	}
	if reason := readPathReason(arg, projectDir); reason != "" {
		return reason
	}
	if mustBeFile && !isRegularFile(filepath.Join(projectDir, arg)) {
		return reasonBashAsk
	}
	return ""
}

func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

package domain

import (
	"os"
	"strings"
)

func bashPathReason(arg, projectDir string, mustBeFile bool) string {
	resolved, inside := resolveInside(arg, projectDir)
	if strings.HasPrefix(arg, "/") || (hasSegment(arg, parentSegment) && !inside) {
		return reasonBashAsk
	}
	if reason := readPathReason(arg, projectDir); reason != "" {
		return reason
	}
	if mustBeFile && !isRegularFile(resolved.abs) {
		return reasonBashAsk
	}
	return ""
}

func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

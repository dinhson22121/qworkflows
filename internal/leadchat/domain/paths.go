package domain

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

var errNotAbsolute = errors.New("path is not absolute")

func insideProject(path, projectDir string) bool {
	if strings.HasPrefix(path, "~") {
		return false
	}
	root, err := resolveDeep(projectDir)
	if err != nil {
		return false
	}
	target := path
	if !filepath.IsAbs(path) {
		target = filepath.Join(projectDir, path)
	}
	resolved, err := resolveDeep(target)
	if err != nil {
		return false
	}
	return isWithin(resolved, root)
}

func isWithin(target, root string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil || filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func resolveDeep(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", errNotAbsolute
	}
	current := filepath.Clean(path)
	var missing []string
	for {
		resolved, err := filepath.EvalSymlinks(current)
		if err == nil {
			return filepath.Join(append([]string{resolved}, missing...)...), nil
		}
		if _, statErr := os.Lstat(current); statErr == nil {
			return "", err
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", err
		}
		missing = append([]string{filepath.Base(current)}, missing...)
		current = parent
	}
}

func resolveDirectory(dir string) (string, bool) {
	if !filepath.IsAbs(dir) {
		return "", false
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", false
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return "", false
	}
	return filepath.Clean(resolved), true
}

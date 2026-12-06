package domain

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

var errNotAbsolute = errors.New("path is not absolute")

type resolvedPath struct {
	abs string
	rel string
}

func resolveInside(path, projectDir string) (resolvedPath, bool) {
	if strings.HasPrefix(path, homePrefix) {
		return resolvedPath{}, false
	}
	root, err := resolveDeep(projectDir)
	if err != nil {
		return resolvedPath{}, false
	}
	start := root
	if filepath.IsAbs(path) {
		start = string(filepath.Separator)
	}
	resolved, err := walkComponents(start, path)
	if err != nil {
		return resolvedPath{}, false
	}
	rel, ok := relativeWithin(resolved, root)
	if !ok {
		return resolvedPath{}, false
	}
	return resolvedPath{abs: resolved, rel: filepath.ToSlash(rel)}, true
}

func relativeWithin(target, root string) (string, bool) {
	rel, err := filepath.Rel(root, target)
	if err != nil || filepath.IsAbs(rel) {
		return "", false
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return rel, true
}

func resolveDeep(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", errNotAbsolute
	}
	return walkComponents(string(filepath.Separator), path)
}

func walkComponents(start, path string) (string, error) {
	current := start
	for _, part := range strings.Split(path, string(filepath.Separator)) {
		next, err := advanceComponent(current, part)
		if err != nil {
			return "", err
		}
		current = next
	}
	return current, nil
}

func advanceComponent(current, part string) (string, error) {
	switch part {
	case "", ".":
		return current, nil
	case parentSegment:
		return filepath.Dir(current), nil
	}
	next := filepath.Join(current, part)
	resolved, err := filepath.EvalSymlinks(next)
	if err == nil {
		return resolved, nil
	}
	if _, statErr := os.Lstat(next); statErr == nil {
		return "", err
	}
	return next, nil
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

func segments(path string) []string {
	return strings.FieldsFunc(path, isPathSeparator)
}

func isPathSeparator(r rune) bool {
	return r == '/' || r == '\\'
}

func hasSegment(path, name string) bool {
	for _, segment := range segments(path) {
		if strings.EqualFold(segment, name) {
			return true
		}
	}
	return false
}

const globChars = "*?[]"

func hasGlobChars(path string) bool {
	return strings.ContainsAny(path, globChars)
}

package infrastructure

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
)

type SourceInspector struct {
	TranscriptsDir string
	AgyDir         string
	SandboxesDir   string
	HomeDir        string
}

func (s SourceInspector) Sources() []application.DataSource {
	home := s.HomeDir
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	sources := []application.DataSource{
		{
			Name:      "Claude Code",
			Kind:      application.SourceKindClaude,
			Path:      shortenHomePath(s.TranscriptsDir, home),
			Available: dirExists(s.TranscriptsDir),
		},
		{
			Name:      "agy",
			Kind:      application.SourceKindAgy,
			Path:      shortenHomePath(s.AgyDir, home),
			Available: dirExists(s.AgyDir),
		},
	}
	for _, name := range listSandboxDirs(s.SandboxesDir) {
		dir := filepath.Join(s.SandboxesDir, name)
		sources = append(sources, application.DataSource{
			Name:      name,
			Kind:      application.SourceKindSandbox,
			Path:      shortenHomePath(dir, home),
			Available: true,
		})
	}
	return sources
}

func dirExists(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func listSandboxDirs(root string) []string {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	return names
}

func shortenHomePath(path, home string) string {
	if path == "" {
		return ""
	}
	clean := filepath.Clean(path)
	if home == "" {
		return clean
	}
	cleanHome := filepath.Clean(home)
	if clean == cleanHome {
		return "~"
	}
	if strings.HasPrefix(clean, cleanHome+string(filepath.Separator)) {
		return "~" + strings.TrimPrefix(clean, cleanHome)
	}
	return clean
}

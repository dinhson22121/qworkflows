package domain

import (
	"path/filepath"
	"slices"
	"strconv"
)

type Catalog struct {
	projects []Project
}

func NewCatalog(dirs []string) (Catalog, []string) {
	builder := catalogBuilder{seen: map[string]bool{}, names: map[string]bool{}}
	var skipped []string
	for _, dir := range dirs {
		if !builder.add(dir) {
			skipped = append(skipped, dir)
		}
	}
	return Catalog{projects: builder.projects}, skipped
}

func (c Catalog) Projects() []Project {
	return slices.Clone(c.projects)
}

func (c Catalog) Find(name string) (Project, bool) {
	for _, project := range c.projects {
		if project.Name == name {
			return project, true
		}
	}
	return Project{}, false
}

type catalogBuilder struct {
	projects []Project
	seen     map[string]bool
	names    map[string]bool
}

func (b *catalogBuilder) add(dir string) bool {
	resolved, ok := resolveDirectory(dir)
	if !ok || b.seen[resolved] {
		return false
	}
	b.seen[resolved] = true
	b.projects = append(b.projects, Project{Name: b.uniqueName(filepath.Base(resolved)), Dir: resolved})
	return true
}

func (b *catalogBuilder) uniqueName(base string) string {
	name := base
	for suffix := 2; b.names[name]; suffix++ {
		name = base + "-" + strconv.Itoa(suffix)
	}
	b.names[name] = true
	return name
}

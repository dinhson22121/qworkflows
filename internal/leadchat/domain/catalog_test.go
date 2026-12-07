package domain

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestNewCatalogNamesAndDeduplicates(t *testing.T) {
	root := t.TempDir()
	alice := mkdirs(t, filepath.Join(root, "alice"))
	other := mkdirs(t, filepath.Join(root, "x", "alice"))
	third := mkdirs(t, filepath.Join(root, "y", "alice"))

	catalog, skipped := NewCatalog([]string{alice, other, third})

	if len(skipped) != 0 {
		t.Fatalf("skipped = %v, want none", skipped)
	}
	got := catalog.Projects()
	wantNames := []string{"alice", "alice-2", "alice-3"}
	for i, name := range wantNames {
		if got[i].Name != name {
			t.Fatalf("project %d name = %q, want %q", i, got[i].Name, name)
		}
	}
}

func TestNewCatalogSkipsInvalidAndDuplicateDirs(t *testing.T) {
	root := t.TempDir()
	dir := mkdirs(t, filepath.Join(root, "demo"))
	file := filepath.Join(root, "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "demo-link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	inputs := []string{"relative/dir", filepath.Join(root, "missing"), file, dir, link, ""}

	catalog, skipped := NewCatalog(inputs)

	if !slices.Equal(skipped, []string{"relative/dir", filepath.Join(root, "missing"), file, link, ""}) {
		t.Fatalf("skipped = %v", skipped)
	}
	if projects := catalog.Projects(); len(projects) != 1 || projects[0].Name != "demo" {
		t.Fatalf("projects = %+v, want single demo", projects)
	}
}

func TestNewCatalogResolvesSymlinkedDirectory(t *testing.T) {
	root := t.TempDir()
	target := mkdirs(t, filepath.Join(root, "real", "demo"))
	link := filepath.Join(root, "linked")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	catalog, _ := NewCatalog([]string{link})

	project, ok := catalog.Find("linked")
	if ok {
		t.Fatalf("found project under symlink name: %+v", project)
	}
	resolvedTarget, err := filepath.EvalSymlinks(target)
	if err != nil {
		t.Fatal(err)
	}
	project, ok = catalog.Find("demo")
	if !ok || project.Dir != resolvedTarget {
		t.Fatalf("Find(demo) = %+v, %v; want dir %q", project, ok, resolvedTarget)
	}
}

func TestCatalogFindAndProjectsCopy(t *testing.T) {
	root := t.TempDir()
	dir := mkdirs(t, filepath.Join(root, "demo"))
	catalog, _ := NewCatalog([]string{dir})

	if _, ok := catalog.Find("unknown"); ok {
		t.Fatal("Find(unknown) reported found")
	}
	projects := catalog.Projects()
	projects[0].Name = "mutated"
	_ = append(projects, Project{Name: "extra"})
	if _, ok := catalog.Find("demo"); !ok {
		t.Fatal("catalog lost project after caller mutated copy")
	}
	if _, ok := catalog.Find("extra"); ok || len(catalog.Projects()) != 1 {
		t.Fatal("catalog changed after caller appended to copy")
	}
}

func TestEmptyCatalog(t *testing.T) {
	catalog, skipped := NewCatalog(nil)

	if len(skipped) != 0 || len(catalog.Projects()) != 0 {
		t.Fatalf("empty catalog = %+v, skipped %v", catalog.Projects(), skipped)
	}
}

func mkdirs(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

package infrastructure

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

func TestBudgetFileKeepsTheBudgetPrivately(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	file := BudgetFile{Path: filepath.Join(dir, "budget.json")}

	if got, err := file.Load(); err != nil || !got.IsEmpty() {
		t.Fatalf("missing file: %+v, %v", got, err)
	}
	want := domain.Budget{DailyUSD: 12.5, DailyTokens: 3_000_000}
	if err := file.Save(want); err != nil {
		t.Fatal(err)
	}
	if got, err := file.Load(); err != nil || got != want {
		t.Fatalf("loaded %+v, %v", got, err)
	}
	info, err := os.Stat(file.Path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, %v", info.Mode(), err)
	}
	folder, _ := os.Stat(dir)
	left, _ := os.ReadDir(dir)
	if folder.Mode().Perm() != 0o700 || len(left) != 1 {
		t.Errorf("folder mode %v, files %d", folder.Mode(), len(left))
	}
}

func TestBudgetFileRefusesContentThatIsNoBudget(t *testing.T) {
	path := filepath.Join(t.TempDir(), "budget.json")
	for _, content := range []string{"not json", `{"daily_usd":-5}`} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, err := (BudgetFile{Path: path}).Load(); err == nil || !got.IsEmpty() {
			t.Errorf("%q: %+v, %v", content, got, err)
		}
	}
}

func TestBudgetFileReportsAFolderItCannotWrite(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	file := BudgetFile{Path: filepath.Join(blocker, "budget.json")}
	if err := file.Save(domain.Budget{DailyUSD: 1}); err == nil {
		t.Error("save must fail")
	}
	if _, err := file.Load(); err == nil {
		t.Error("load must fail")
	}
}

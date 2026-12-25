package config

import (
	"path/filepath"
	"testing"
)

func TestBudgetFileSitsInTheAppDataUnlessToldOtherwise(t *testing.T) {
	values := map[string]string{"GOOGLE_CLIENT_ID": "id", "GOOGLE_CLIENT_SECRET": "s", "QW_ALLOWED_EMAILS": "a@b.c", "QW_SESSION_SECRET": "x"}
	home := t.TempDir()
	cfg, _ := FromEnv(func(key string) string { return values[key] }, home)
	if want := filepath.Join(home, ".qworkflows", "budget.json"); cfg.BudgetFile != want {
		t.Errorf("BudgetFile = %q, want %q", cfg.BudgetFile, want)
	}
	values["QW_BUDGET_FILE"] = "/elsewhere/budget.json"
	cfg, _ = FromEnv(func(key string) string { return values[key] }, home)
	if cfg.BudgetFile != "/elsewhere/budget.json" {
		t.Errorf("BudgetFile = %q", cfg.BudgetFile)
	}
}

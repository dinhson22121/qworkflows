package i18n

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestServerDateTimeMatchesTheSharedFixture(t *testing.T) {
	raw, err := os.ReadFile("../../../tests/fixtures/date_format.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		At string `json:"at"`
		VI string `json:"vi"`
		EN string `json:"en"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	local := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = local })
	bundle, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		at, err := time.Parse(time.RFC3339, row.At)
		if err != nil {
			t.Fatal(err)
		}
		if got := bundle.DateTime(VI, at); got != row.VI {
			t.Errorf("vi %s = %q, want %q", row.At, got, row.VI)
		}
		if got := bundle.DateTime(EN, at); got != row.EN {
			t.Errorf("en %s = %q, want %q", row.At, got, row.EN)
		}
	}
}

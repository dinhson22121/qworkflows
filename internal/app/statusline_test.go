package app

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	dashboardinfra "github.com/dinhson22121/qworkflows/internal/dashboard/infrastructure"
)

func TestRunStatusLineKeepsTheSavedValuesWithoutRateLimits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "limits.json")
	for _, input := range []string{
		`{"rate_limits":{"five_hour":{"used_percentage":12,"resets_at":1800000000}}}`,
		`{"model":{"display_name":"Opus"}}`,
	} {
		if err := RunStatusLine(strings.NewReader(input), &bytes.Buffer{}, path); err != nil {
			t.Fatal(err)
		}
	}

	saved, err := dashboardinfra.LimitsFile{Path: path}.Load()
	if err != nil || saved.FiveHour == nil || saved.FiveHour.UsedPercent != 12 {
		t.Errorf("saved = %+v, %v", saved, err)
	}
}

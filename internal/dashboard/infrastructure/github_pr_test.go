package infrastructure

import (
	"testing"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
)

func TestCIFromChecksMatrix(t *testing.T) {
	tests := []struct {
		name  string
		items []checkItem
		want  application.CIState
	}{
		{name: "empty rollup is unknown", items: nil, want: application.CIUnknown},
		{name: "completed success is passing", items: []checkItem{{Status: "COMPLETED", Conclusion: "SUCCESS"}}, want: application.CIPassing},
		{name: "neutral and skipped conclusions pass", items: []checkItem{{Status: "COMPLETED", Conclusion: "NEUTRAL"}, {Status: "COMPLETED", Conclusion: "SKIPPED"}}, want: application.CIPassing},
		{name: "status context success passes", items: []checkItem{{State: "SUCCESS"}}, want: application.CIPassing},
		{name: "in progress is pending", items: []checkItem{{Status: "IN_PROGRESS"}}, want: application.CIPending},
		{name: "expected status context is pending", items: []checkItem{{State: "EXPECTED"}}, want: application.CIPending},
		{name: "failure conclusion fails", items: []checkItem{{Status: "COMPLETED", Conclusion: "FAILURE"}}, want: application.CIFailing},
		{name: "timed out conclusion fails", items: []checkItem{{Status: "COMPLETED", Conclusion: "TIMED_OUT"}}, want: application.CIFailing},
		{name: "cancelled conclusion fails", items: []checkItem{{Status: "COMPLETED", Conclusion: "CANCELLED"}}, want: application.CIFailing},
		{name: "startup failure fails", items: []checkItem{{Status: "COMPLETED", Conclusion: "STARTUP_FAILURE"}}, want: application.CIFailing},
		{name: "stale fails", items: []checkItem{{Status: "COMPLETED", Conclusion: "STALE"}}, want: application.CIFailing},
		{name: "completed without conclusion fails", items: []checkItem{{Status: "COMPLETED"}}, want: application.CIFailing},
		{name: "unknown conclusion fails", items: []checkItem{{Status: "COMPLETED", Conclusion: "SOMETHING_NEW"}}, want: application.CIFailing},
		{name: "action required conclusion fails", items: []checkItem{{Status: "COMPLETED", Conclusion: "ACTION_REQUIRED"}}, want: application.CIFailing},
		{name: "error state fails", items: []checkItem{{State: "ERROR"}}, want: application.CIFailing},
		{name: "failure state fails", items: []checkItem{{State: "FAILURE"}}, want: application.CIFailing},
		{name: "failure beats pending", items: []checkItem{{Status: "IN_PROGRESS"}, {State: "FAILURE"}}, want: application.CIFailing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ciFromChecks(tt.items); got != tt.want {
				t.Errorf("ciFromChecks() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParsePullRequestRejectsInvalidJSON(t *testing.T) {
	if _, err := parsePullRequest([]byte("{not json")); err == nil {
		t.Error("parsePullRequest() error = nil, want error")
	}
}

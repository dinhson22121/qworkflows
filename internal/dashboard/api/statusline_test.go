package api

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

type fakeRecorder struct {
	got domain.UsageLimits
	err error
}

func (f *fakeRecorder) Execute(reported domain.UsageLimits) error {
	f.got = reported
	return f.err
}

func TestStatusLinePrintsOneLineAndRecordsBothLimits(t *testing.T) {
	input := `{"model":{"display_name":"Opus\n\u001b[31m 5.5"},"rate_limits":{"five_hour":{"used_percentage":23.5,"resets_at":1800000000},"seven_day":{"used_percentage":41.2,"resets_at":1800400000}}}`
	recorder, out := &fakeRecorder{}, &bytes.Buffer{}

	if err := RunStatusLine(strings.NewReader(input), out, recorder); err != nil {
		t.Fatal(err)
	}

	if got := out.String(); got != "Opus[31m 5.5 · 5h 24% · 7d 41%\n" {
		t.Errorf("output = %q", got)
	}
	if recorder.got.FiveHour == nil || !recorder.got.FiveHour.ResetsAt.Equal(time.Unix(1_800_000_000, 0)) || recorder.got.SevenDay.UsedPercent != 41.2 {
		t.Errorf("recorded = %+v", recorder.got)
	}
}

func TestStatusLineIgnoresMissingAndBrokenWindows(t *testing.T) {
	for _, input := range []string{
		`{}`,
		`{"rate_limits":null}`,
		`{"rate_limits":{"five_hour":{"used_percentage":null,"resets_at":1800000000},"seven_day":{"used_percentage":-1,"resets_at":1800000000}}}`,
		`{"rate_limits":{"five_hour":{"used_percentage":5},"seven_day":{"used_percentage":5,"resets_at":0}}}`,
		`{"rate_limits":{"five_hour":{"used_percentage":101,"resets_at":1800000000},"seven_day":{"used_percentage":5,"resets_at":1e300}}}`,
	} {
		recorder, out := &fakeRecorder{}, &bytes.Buffer{}

		if err := RunStatusLine(strings.NewReader(input), out, recorder); err != nil {
			t.Fatal(err)
		}

		if out.String() != "Claude\n" || !recorder.got.IsEmpty() {
			t.Errorf("%s: output = %q, recorded = %+v", input, out.String(), recorder.got)
		}
	}
}

func TestStatusLineReportsErrors(t *testing.T) {
	if err := RunStatusLine(strings.NewReader("not json"), &bytes.Buffer{}, &fakeRecorder{}); err == nil {
		t.Error("invalid input: error = nil")
	}
	failure, out := errors.New("disk full"), &bytes.Buffer{}
	if err := RunStatusLine(strings.NewReader("{}"), out, &fakeRecorder{err: failure}); !errors.Is(err, failure) || out.Len() == 0 {
		t.Errorf("error = %v, output = %q; want the line and the save error", err, out.String())
	}
}

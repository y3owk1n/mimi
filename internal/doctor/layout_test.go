package doctor_test

import (
	"strings"
	"testing"
	"time"

	"github.com/y3owk1n/mimi/internal/config"
	"github.com/y3owk1n/mimi/internal/doctor"
)

const (
	shell  = "/bin/sh"
	sample = "bsp.py"

	// keepFrames is a jq filter that leaves every window where it is.
	keepFrames = `{frames: [.windows[] | {number, frame}], state: null}`
)

func TestRunLayout_CountsTheFramesALayoutAnswers(t *testing.T) {
	run := doctor.RunLayout(t.Context(), shell, `jq -c '`+keepFrames+`'`, time.Second)
	if run.Err != nil || run.Frames != run.Windows || run.Frames == 0 || run.Empty {
		t.Fatalf("got %+v", run)
	}

	check := doctor.Assess(doctor.Facts{Config: &config.Config{}, Layouts: []doctor.LayoutRun{run}})
	if got := statusOf(t, check, "layout"); got.Status != doctor.Pass {
		t.Fatalf("got %+v", got)
	}
}

func TestRunLayout_ReportsEachWayALayoutBreaks(t *testing.T) {
	cases := []struct {
		name, command string
		want          doctor.Status
		detail        string
	}{
		{"exits non-zero", "echo boom >&2; exit 1", doctor.Fail, "boom"},
		{"prints bad JSON", "echo '{'", doctor.Fail, "decoding layout output"},
		{"times out", "sleep 5", doctor.Fail, "timed out"},
		{"prints nothing", "cat >/dev/null", doctor.Warn, "printed nothing"},
		{
			"moves nothing",
			`echo '{"frames":[],"state":null}'`,
			doctor.Warn,
			"no frames for 1 window(s)",
		},
		{
			"breaks on more than two windows",
			`jq -c 'if (.windows | length) > 2 then error("boom") else ` + keepFrames + ` end'`,
			doctor.Fail,
			"with 5 window(s)",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			run := doctor.RunLayout(t.Context(), shell, testCase.command, 200*time.Millisecond)

			facts := doctor.Facts{Config: &config.Config{}, Layouts: []doctor.LayoutRun{run}}

			check := statusOf(t, doctor.Assess(facts), "layout")
			if check.Status != testCase.want || !strings.Contains(check.Detail, testCase.detail) {
				t.Fatalf("got %+v", check)
			}
		})
	}
}

func TestAssess_NoLayoutSkips(t *testing.T) {
	check := statusOf(t, doctor.Assess(doctor.Facts{Config: &config.Config{}}), "layout")
	if check.Status != doctor.Skip {
		t.Fatalf("got %+v", check)
	}
}

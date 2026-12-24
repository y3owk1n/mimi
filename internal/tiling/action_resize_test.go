//nolint:testpackage // uses movingDesktop, which sets the resize grace
package tiling

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/y3owk1n/mimi/internal/events"
)

// TestEngine_Run_LaysOutAnActionResizeInsideTheGrace pins that a window an
// action resizes right after a pass runs a pass that tells the layout of the
// resize, when any other resize is taken for the engine's own write.
func TestEngine_Run_LaysOutAnActionResizeInsideTheGrace(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		// by is how much wider the window gets.
		by float64
		// during has the resize land while the layout runs.
		during bool
		// focus has a focus event come before the resize event.
		focus bool
		// settle is how long the resize event comes after the resize.
		settle time.Duration
	}{
		{name: "after the pass", by: -300},
		{name: "before the pass for a focus change", by: -300, focus: true},
		{name: "during the pass", by: -300, during: true},
		{
			name:   "before the engine reads its frames back",
			by:     -300,
			settle: 400 * time.Millisecond,
		},
		{
			// A window larger than asked is written once more when it
			// still is after confirmRefusal.
			name:   "before the engine writes a refused frame again",
			by:     300,
			settle: 2 * confirmRefusal,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			started, resized := filepath.Join(dir, "started"), filepath.Join(dir, "resized")
			told := filepath.Join(dir, "told")

			// The layout notes a resize it is told of, and in the first pass
			// waits for the resize when the case asks for that.
			layout := `input=$(cat); case "$input" in *'"event":{"kind":"window_resize"'*) echo x >>'` + told + `';; `
			if testCase.during {
				layout += `*'"startup"'*) touch '` + started + `'; while [ ! -e '` + resized +
					`' ]; do sleep 0.01; done;; `
			}

			layout += `esac; printf '%s' "$input" | ` + fillLayout

			desktop := newMovingDesktop()
			sub := runMoving(t, desktop, layout)

			if testCase.during {
				waitForFile(t, started)
			} else {
				waitForCount(t, desktop.snappingDesktop, 1)
			}

			desktop.widen(testCase.by)

			err := os.WriteFile(resized, nil, 0o600)
			if err != nil {
				t.Fatalf("WriteFile() error = %v", err)
			}

			time.Sleep(testCase.settle)

			if testCase.focus {
				sub <- events.Event{Kind: events.WindowFocus, PID: 10}

				waitForFile(t, told)
			}

			sub <- events.Event{Kind: events.WindowResize, PID: 10}

			waitForFile(t, told)
			time.Sleep(200 * time.Millisecond)

			sub <- events.Event{Kind: events.WindowResize, PID: 10}

			time.Sleep(200 * time.Millisecond)

			runs, err := os.ReadFile(told)
			if err != nil {
				t.Fatalf("ReadFile() error = %v", err)
			}

			if got := strings.Count(string(runs), "x"); got != 1 {
				t.Errorf("layout runs told of the resize = %d, want 1", got)
			}
		})
	}
}
